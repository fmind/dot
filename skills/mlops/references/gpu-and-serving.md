---
name: gpu-and-serving
description: "PyTorch CUDA/CPU uv indexes, safetensors, and bounded vLLM GPU serving."
---

# GPU PyTorch & Model Serving

Configure reproducible PyTorch wheels via `uv` index routing and run bounded open-weight inference with vLLM on GCE, GKE, or Cloud Run GPU.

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

## Safe Weight Loading & Reproducibility

- **Safetensors first**: Load `.safetensors` from pinned SHA revisions (never `main`), passing `weights_only=True` on any `torch.load(...)` fallback.
- **Trust audit**: Audit `trust_remote_code=True` in place before loading custom model code.
- **Inference parity**: Wrap inference in `model.eval()` and `with torch.inference_mode():` to avoid dropout, BatchNorm skew, or autograd leaks.
- **Seeds and precision**: Pass explicit `torch.Generator` seeds and use `torch.amp.autocast("cuda", dtype=torch.bfloat16)` on Ampere+ GPUs.
- **Disk headroom**: Check space before multi-GB downloads per [hf](../../cloud-ops/references/saas-ops.md#hugging-face) via `dot doctor --headroom`.

## Self-Hosted Serving (vLLM)

- **OpenAI-compatible serving**: Bind loopback or private networks and pair clients with [openai-and-openrouter](../../agent-frameworks/references/openai-and-openrouter.md).
- **Quantization gates**: Benchmark `FP8`, `INT4`, or GGUF against the baseline across cohort slices, checking TTFT and TPOT tail SLOs under load.
- **Cold starts**: Stream verified weights from Artifact Registry or GCS, size `startup_probe` above load time, and check VRAM before raising `--max-model-len`.

```bash
vllm serve <pinned-model-or-path> --revision <sha> --host 127.0.0.1 --port 8000 \
  --max-model-len <N> --gpu-memory-utilization 0.85 --max-num-seqs <N>
```
