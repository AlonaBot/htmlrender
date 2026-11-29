"""供现有 AstrBot 插件调用的 HTTP 示例；endpoint 指向同一套共享 Go 服务。"""

import asyncio
import json
from urllib.error import HTTPError
from urllib.request import Request, urlopen

from astrbot.api.message_components import Image


async def render_image(
    html: str,
    endpoint: str = "http://127.0.0.1:8999/text2img",
    engine: str = "blitz",
    token: str = "",
) -> Image:
    """将调用方生成的 HTML 渲染为 AstrBot 图片消息段。"""

    def request_image() -> bytes:
        body = json.dumps(
            {"html": html, "engine": engine, "options": {"type": "png"}},
            ensure_ascii=False,
        ).encode("utf-8")
        headers = {"Content-Type": "application/json"}
        if token:
            headers["Authorization"] = "Bearer " + token
        request = Request(
            endpoint.rstrip("/") + "/generate",
            data=body,
            headers=headers,
        )
        try:
            with urlopen(request) as response:
                return response.read()
        except HTTPError as error:
            detail = error.read().decode("utf-8")
            raise RuntimeError(f"T2I HTTP {error.code}: {detail}") from error

    return Image.fromBytes(await asyncio.to_thread(request_image))


# 在现有插件的 async 命令处理函数中：
# image = await render_image("<h1>你好，世界</h1>")
# yield event.chain_result([image])
