/* Blitz HTML 渲染的 C ABI。
 *
 * 同一 Context 的渲染由内部锁串行化；错误消息与调用线程绑定。
 * 返回的非空 BlitzImage 由 blitz_image_free 释放，宿主持有 Context 生命周期。
 */
#ifndef BLITZ_H
#define BLITZ_H

#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

#define BLITZ_OK                 0
#define BLITZ_ERR_INVALID_ARG   -1
#define BLITZ_ERR_INVALID_UTF8  -2
#define BLITZ_ERR_NETWORK       -4
#define BLITZ_ERR_RENDER        -6
#define BLITZ_ERR_PANIC         -7

#define BLITZ_COLOR_SCHEME_LIGHT 0u
#define BLITZ_COLOR_SCHEME_DARK  1u

/* 选择 @media 样式；print 只改变样式，@page 与 page-break-* 仍被略过。 */
#define BLITZ_MEDIA_TYPE_SCREEN  0u
#define BLITZ_MEDIA_TYPE_PRINT   1u

typedef struct BlitzContext BlitzContext;

typedef struct {
    uint32_t    width;              /* CSS 像素；0 使用 1200 */
    uint32_t    height;             /* CSS 像素；0 使用 800 */
    float       scale;              /* 物理像素缩放；小于等于零使用 1.0 */
    uint32_t    max_height;         /* CSS 像素上限；0 使用 4000 */
    /* CPU 渲染器按 16 位计数并向上对齐瓦片；物理宽度上限为 65408，
     * 物理高度上限为 65532。缩放后的尺寸超限时返回 BLITZ_ERR_INVALID_ARG，
     * 错误消息保留方向、请求尺寸和上限。 */
    uint32_t    color_scheme;       /* 取 BLITZ_COLOR_SCHEME_* */
    uint32_t    background_rgba;    /* 0xRRGGBBAA；alpha 为零时透明 */
    uint32_t    net_timeout_ms;     /* 毫秒；0 使用 10000 */
    const char *user_agent;         /* NULL 使用库默认值 */
    uint8_t     enable_net;         /* 零关闭子资源获取 */
    uint8_t     fit_content_height; /* 非零时随文档扩展高度 */
    uint8_t     media_type;         /* 取 BLITZ_MEDIA_TYPE_* */
    uint8_t     _reserved[1];
    const char *selector;           /* NULL 截取页面，其他值截取首个匹配元素 */
} BlitzRenderOptions;

typedef struct {
    uint8_t *data;   /* RGBA8，行优先 */
    size_t   len;
    size_t   cap;    /* Rust 分配信息，宿主只读 */
    uint32_t width;  /* 物理像素宽度 */
    uint32_t height; /* 物理像素高度 */
    uint32_t stride; /* 每行字节数 */
} BlitzImage;

/* 返回调用线程最近一次失败的消息，无错误时返回 NULL。
 * 指针由库持有，下一次 blitz_* 调用后失效；宿主按需复制。 */
const char *blitz_last_error_message(void);

BlitzRenderOptions blitz_render_options_default(void);

/* worker_threads 为零时由 tokio 选择；失败返回 NULL。 */
BlitzContext *blitz_context_new(uint32_t worker_threads);
void          blitz_context_free(BlitzContext *ctx);

/* opts 可为 NULL，此时采用默认渲染参数。 */
int blitz_render_html(BlitzContext       *ctx,
                      const char         *html,
                      const char         *base_url, /* 可为 NULL */
                      const BlitzRenderOptions *opts,
                      BlitzImage         *out);

void blitz_image_free(BlitzImage *image);

#ifdef __cplusplus
}
#endif

#endif /* BLITZ_H */
