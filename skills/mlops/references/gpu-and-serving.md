---
name: gpu-and-serving
description: "Configure PyTorch CUDA/CPU uv indexes, safetensors, Hugging Face CLI, and bounded vLLM GPU serving."
---

# GPU PyTorch, Hugging Face & Model Serving

Configure reproducible PyTorch wheels via `uv` index routing, manage model weights safely with `hf`, and run bounded vLLM inference on GCE or Cloud Run GPU.

## PyTorch via `uv` (`[tool.uv.sources]`)

- Route CUDA vs CPU wheels explicitly using the `<cuda>` tag from the [uv PyTorch guide](https://docs.astral.sh/uv/guides/integration/pytorch/) so non-Linux hosts lock CPU wheels.
- Add mutually exclusive `cpu` and `<cuda>` extras with `[tool.uv] conflicts` when Linux CPU CI runners must stay on CPU wheels.

```toml
[[tool.uv.index]]
name = "pytorch-cpu"
url = "https://download.pytorch.org/whl/cpu"
explicit = true

[[tool.uv.index]]
name = "pytorch-<cuda>"
url = "https://download.pytorch.org/whl/<cuda>"
explicit = true

[tool.uv.sources]
torch = [
  { index = "pytorch-cpu", marker = "sys_platform != 'linux'" },
  { index = "pytorch-<cuda>", marker = "sys_platform == 'linux'" },
]
```

## Safe weight loading & Hugging Face (`hf`)

- **Safetensors first**: Load `.safetensors` from pinned SHA revisions (never `main`).
- **Fallback & remote code**: Pass `weights_only=True` on any `torch.load(...)` fallback, and audit `trust_remote_code=True` in place.
- **Inference parity**: Wrap inference in `model.eval()` and `with torch.inference_mode():`.
- **Seeds & precision**: Pass explicit `torch.Generator` seeds and use `bfloat16` autocast on Ampere+ GPUs.
- **Hugging Face CLI**: Pin `pypi:huggingface_hub` per project with `HF_HUB_DISABLE_TELEMETRY=1` and check disk space (`df -h`).
- **HF auth & revisions**: Verify `hf auth whoami` (never `hf auth token`) and pass `--revision <sha>`.
- **HF writes & jobs**: Always pass `--private` on creates/uploads, preview deletes with `--dry-run`, and pass job secrets by name (`--secrets HF_TOKEN`).

## Self-hosted serving (vLLM)

- **OpenAI-compatible serving**: Bind loopback or private networks and pair clients with [providers](../../agent-frameworks/references/providers.md).
- **Quantization**: Benchmark `FP8`/`INT4`/GGUF across cohort slices (TTFT/TPOT SLOs) and verify VRAM before raising `--max-model-len`.
- **Cold starts**: Stream verified weights from Artifact Registry or GCS and size `startup_probe` above load time.

```bash
vllm serve <pinned-model-or-path> --revision <sha> --host 127.0.0.1 --port 8000 \
  --max-model-len <N> --gpu-memory-utilization 0.85 --max-num-seqs <N>
```
