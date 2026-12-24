---
name: gpu-and-serving
description: "PyTorch CUDA/CPU uv indexes, safetensors, and bounded vLLM GPU serving."
---

# GPU PyTorch & Model Serving

Configure reproducible PyTorch wheels with `uv` index routing and run bounded open-weight inference with vLLM on GCE, GKE, or Cloud Run GPU.

## PyTorch via `uv` (`[tool.uv.sources]`)

- Route CUDA vs CPU wheels explicitly in `pyproject.toml` using the current CUDA tag (`<cuda>`) from the uv PyTorch guide so non-Linux machines lock CPU wheels without manual `pip install`.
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

- **Safetensors and `weights_only=True`**: Load weights from verified `.safetensors` revisions (`hf` pinned SHA, never `main`).
- **Safe fallback loading**: Pass `weights_only=True` on any `torch.load(...)` fallback, and audit `trust_remote_code=True` in place.
- **Inference-mode parity**: Wrap PyTorch inference in `model.eval()` and `with torch.inference_mode():` to prevent dropout, BatchNorm skew, or autograd leaks.
- **Determinism and mixed precision**: Pass explicit `torch.Generator` seeds for sampling and dataloaders, and use `torch.amp.autocast("cuda", dtype=torch.bfloat16)` on Ampere+ GPUs.
- **Headroom before pulls**: Check disk headroom before downloading multi-GB checkpoints per [hf](../../cloud-ops/references/hf.md).

```bash
dot doctor --headroom
```

## Self-Hosted Serving (vLLM)

- **OpenAI-compatible backend**: Serve approved open-weight checkpoints with explicit resource bounds and pair clients with [openai-and-openrouter](../../agent-frameworks/references/openai-and-openrouter.md).
- **Quantization and latency SLO gates**: Benchmark `FP8`, `INT4`, or GGUF weights against the unquantized baseline across cohort slices, verifying TTFT and TPOT tail-latency SLOs under target concurrency.
- **Cloud Run and GKE cold starts**: Stream verified weights from Artifact Registry or GCS, set `startup_probe` timeout above load duration, and verify VRAM headroom before raising `--max-model-len`.

```bash
vllm serve <pinned-model-or-path> --revision <sha> --host 127.0.0.1 --port 8000 \
  --max-model-len <N> --gpu-memory-utilization 0.85 --max-num-seqs <N>
```

## Documentation

- [uv PyTorch guide](https://docs.astral.sh/uv/guides/integration/pytorch/)
- [vLLM docs](https://docs.vllm.ai/)
- [Safetensors](https://huggingface.co/docs/safetensors/)
