//! 按渲染期限与 User-Agent 获取子资源，实现 blitz_traits::net::NetProvider。
//!
//! blitz-net 固定启用 native-tls，会给下游引入 OpenSSL；这里使用现有 reqwest，
//! 由 Cargo feature 选择 TLS 提供者。资源送达后才减少在途计数，供渲染结算判断。

use std::ffi::c_int;
use std::future::poll_fn;
use std::pin::pin;
use std::sync::atomic::{AtomicUsize, Ordering};
use std::sync::{Arc, Mutex};
use std::task::Poll;

use blitz_traits::net::{Body, Bytes, NetHandler, NetProvider, Request};
use data_url::DataUrl;

use crate::{BLITZ_ERR_NETWORK, ResolvedOptions};

pub(crate) struct Provider {
    client: reqwest::Client,
    /// 已启动、尚未送达的请求数；render 的结算循环读取此计数。
    pending: Arc<AtomicUsize>,
    started: AtomicUsize,
    failures: Arc<Mutex<Vec<String>>>,
}

impl Provider {
    pub(crate) fn new(options: &ResolvedOptions) -> Result<Self, (c_int, String)> {
        let client = reqwest::Client::builder()
            .timeout(options.net_timeout)
            .user_agent(&options.user_agent)
            .build()
            .map_err(|e| (BLITZ_ERR_NETWORK, format!("http client: {e:?}")))?;

        Ok(Self {
            client,
            pending: Arc::new(AtomicUsize::new(0)),
            started: AtomicUsize::new(0),
            failures: Arc::new(Mutex::new(Vec::new())),
        })
    }

    /// has_pending 报告是否仍有请求尚未送达资源字节。
    pub(crate) fn has_pending(&self) -> bool {
        self.pending.load(Ordering::SeqCst) > 0
    }

    pub(crate) fn started(&self) -> usize {
        self.started.load(Ordering::SeqCst)
    }

    pub(crate) fn failures(&self) -> Vec<String> {
        self.failures.lock().unwrap().clone()
    }
}

impl NetProvider for Provider {
    fn fetch(&self, _doc_id: usize, request: Request, handler: Box<dyn NetHandler>) {
        self.started.fetch_add(1, Ordering::SeqCst);
        let client = self.client.clone();
        let guard = PendingGuard::new(self.pending.clone());
        let signal = request.signal.clone();
        let failures = self.failures.clone();

        tokio::spawn(async move {
            let result = match signal {
                // AbortSignal 只有 AtomicBool，每次 poll 时检查它以传播取消。
                Some(signal) => {
                    let mut fut = pin!(fetch_inner(client, request));
                    poll_fn(|cx| {
                        if signal.aborted() {
                            return Poll::Ready(Err("aborted".to_owned()));
                        }
                        fut.as_mut().poll(cx)
                    })
                    .await
                }
                None => fetch_inner(client, request).await,
            };

            match result {
                Ok((resolved_url, bytes)) => handler.bytes(resolved_url, bytes),
                Err(error) => failures.lock().unwrap().push(error),
            }

            // 字节交给文档后才减少计数，保证 render 看到零时已消费全部资源。
            drop(guard);
        });
    }
}

// 资源任务 panic 或提前丢弃时也归还计数，避免后续结算一直等待到期限。
struct PendingGuard(Arc<AtomicUsize>);

impl PendingGuard {
    fn new(count: Arc<AtomicUsize>) -> Self {
        count.fetch_add(1, Ordering::SeqCst);
        Self(count)
    }
}

impl Drop for PendingGuard {
    fn drop(&mut self) {
        self.0.fetch_sub(1, Ordering::SeqCst);
    }
}

async fn fetch_inner(client: reqwest::Client, request: Request) -> Result<(String, Bytes), String> {
    match request.url.scheme() {
        "data" => {
            let url = DataUrl::process(request.url.as_str())
                .map_err(|e| format!("data url {}: {e:?}", request.url))?;
            let (bytes, _fragment) = url
                .decode_to_vec()
                .map_err(|e| format!("data url base64 {}: {e:?}", request.url))?;
            Ok((request.url.to_string(), Bytes::from(bytes)))
        }
        "file" => {
            let path = request
                .url
                .to_file_path()
                .map_err(|_| format!("bad file url: {}", request.url))?;
            let bytes =
                std::fs::read(&path).map_err(|e| format!("read {}: {e}", path.display()))?;
            Ok((request.url.to_string(), Bytes::from(bytes)))
        }
        _ => fetch_http(client, request).await,
    }
}

async fn fetch_http(client: reqwest::Client, request: Request) -> Result<(String, Bytes), String> {
    let url = request.url;
    let content_type = request.content_type;

    let mut req = client.request(request.method, url).headers(request.headers);
    if let Some(content_type) = content_type.as_deref() {
        req = req.header("Content-Type", content_type);
    }
    req = apply_body(req, request.body, content_type.as_deref());

    // reqwest 的 Debug 错误保留 URL 与底层原因，跨 C ABI 时完整传递。
    let response = req.send().await.map_err(|e| format!("{e:?}"))?;
    let status = response.status();
    let final_url = response.url().to_string();

    if !status.is_success() {
        return Err(format!("HTTP {status} for {final_url}"));
    }

    let bytes = response
        .bytes()
        .await
        .map_err(|e| format!("body of {final_url}: {e:?}"))?;
    Ok((final_url, bytes))
}

fn apply_body(
    req: reqwest::RequestBuilder,
    body: Body,
    content_type: Option<&str>,
) -> reqwest::RequestBuilder {
    match body {
        Body::Bytes(bytes) => req.body(bytes),
        // 当前调用只发送 URL 编码表单；直接复用 url 编码器，沿用现有依赖。
        Body::Form(form) if content_type == Some("application/x-www-form-urlencoded") => {
            let mut encoded = url::form_urlencoded::Serializer::new(String::new());
            for entry in form.iter() {
                encoded.append_pair(&entry.name, entry.value.as_ref());
            }
            req.body(encoded.finish())
        }
        Body::Form(_) | Body::Empty => req,
    }
}
