"""Run the local Wiki embedding model on the InsightScope loopback port."""

import argparse
import json
import sys
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path

MODEL = "BAAI/bge-small-zh-v1.5"
HOST = "127.0.0.1"
PORT = 18765
MAX_BODY = 256 * 1024


def load_encoder(model_dir):
    sys.path.insert(0, str(model_dir / "deps"))
    import numpy as np
    import onnxruntime as ort
    from tokenizers import Tokenizer

    tokenizer = Tokenizer.from_file(str(model_dir / "tokenizer.json"))
    tokenizer.enable_truncation(max_length=512)
    tokenizer.enable_padding(pad_id=0, pad_token="[PAD]")
    options = ort.SessionOptions()
    options.intra_op_num_threads = 2
    session = ort.InferenceSession(
        str(model_dir / "verified-model.onnx"), options, providers=["CPUExecutionProvider"]
    )
    input_names = [item.name for item in session.get_inputs()]

    def embed(texts):
        vectors = []
        for start in range(0, len(texts), 16):
            batch = tokenizer.encode_batch(texts[start : start + 16])
            features = {
                "input_ids": [item.ids for item in batch],
                "attention_mask": [item.attention_mask for item in batch],
                "token_type_ids": [item.type_ids for item in batch],
            }
            inputs = {name: np.asarray(features[name], dtype=np.int64) for name in input_names}
            output = session.run(None, inputs)[0]
            vectors.extend((output[:, 0, :] if output.ndim == 3 else output).tolist())
        return vectors

    return embed


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--model-dir", type=Path, required=True)
    args = parser.parse_args()
    embed = load_encoder(args.model_dir.resolve())

    class Handler(BaseHTTPRequestHandler):
        def setup(self):
            self.request.settimeout(5)
            super().setup()

        def json(self, status, payload):
            body = json.dumps(payload, allow_nan=False).encode("utf-8")
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def do_GET(self):
            if self.headers.get("Host") == f"{HOST}:{PORT}" and self.path == "/health":
                self.json(200, {"model": MODEL})
            else:
                self.json(404, {"error": "Not found"})

        def do_POST(self):
            if self.headers.get("Host") != f"{HOST}:{PORT}" or self.path != "/v1/embeddings":
                self.json(404, {"error": "Not found"})
                return
            if self.headers.get_content_type() != "application/json":
                self.json(415, {"error": "Expected application/json"})
                return
            try:
                size = int(self.headers.get("Content-Length", "0"))
                if not 0 < size <= MAX_BODY:
                    self.json(413, {"error": "Invalid request size"})
                    return
                payload = json.loads(self.rfile.read(size))
                texts = payload["input"]
                if (
                    payload.get("model") != MODEL
                    or not isinstance(texts, list)
                    or not 1 <= len(texts) <= 101
                    or any(not isinstance(text, str) or not 1 <= len(text) <= 500 for text in texts)
                ):
                    raise ValueError("invalid model or input")
            except (ValueError, KeyError, TypeError, UnicodeError, TimeoutError):
                self.json(400, {"error": "Invalid embedding request"})
                return
            try:
                vectors = embed(texts)
            except Exception:
                self.json(500, {"error": "Embedding inference failed"})
                return
            self.json(200, {"data": [
                {"index": index, "embedding": vector} for index, vector in enumerate(vectors)
            ], "model": MODEL})

    with HTTPServer((HOST, PORT), Handler) as server:
        server.serve_forever()


if __name__ == "__main__":
    main()
