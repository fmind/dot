---
name: gpu-and-serving
description: "PyTorch CUDA/CPU uv indexes, safetensors, and bounded vLLM GPU serving."
---

# GPU PyTorch & Model Serving

Configure reproducible PyTorch wheels with `uv` index routing and run bounded open-weight inference with vLLM on GCE, GKE, or Cloud Run GPU.

## PyTorch via `uv` (`[tool.uv.sources]`)

Route CUDA vs CPU wheels explicitly in `pyproject.toml` so non-Linux dev machines lock CPU wheels alongside Linux GPU hosts without manual `pip install` (PyTorch 2.15+ defaults to `cu132`, retiring `cu128`; use mutually exclusive `cpu`/`cu132` extras with `[tool.uv] conflicts` when Linux CPU CI runners stay on CPU):

```toml
[[tool.uv.index]]
name = "pytorch-cpu"
url = "https://download.pytorch.org/whl/cpu"
explicit = true

[[tool.uv.index]]
name = "pytorch-cu132"
url = "https://download.pytorch.org/whl/cu132"
explicit = true

[tool.uv.sources]
torch = [
  { index = "pytorch-cpu", marker = "sys_platform != 'linux'" },
  { index = "pytorch-cu132", marker = "sys_platform == 'linux'" },
]
```

## Safe Weight Loading & Reproducibility

- **Safetensors and `weights_only=True`**: Load weights exclusively from verified `.safetensors` revisions (`hf` pinned SHA commit, never unpinned `main`), pass `weights_only=True` on any `torch.load(...)` fallback, and forbid `trust_remote_code=True` unless audited in place.
- **Inference-mode parity**: Wrap PyTorch inference in `model.eval()` and `with torch.inference_mode():` to prevent dropout and BatchNorm skew or autograd leaks.
- **Determinism and mixed precision**: Pass explicit `torch.Generator` seeds for sampling and dataloaders, and use `torch.amp.autocast("cuda", dtype=torch.bfloat16)` on Ampere+ GPUs.
- **Headroom before pulls**: Run `dot doctor --headroom` before pulling multi-GB checkpoints ([hf](../../cloud-ops/references/hf.md)).

## Self-Hosted Serving (`vLLM`)

- **OpenAI-compatible backend**: Serve approved open-weight checkpoints with explicit resource bounds and pair clients with [openai-and-openrouter](../../agent-frameworks/references/openai-and-openrouter.md).
- **Quantization and latency SLO gates**: Benchmark quantized weights (`FP8`, `INT4`, GGUF) against the unquantized baseline across target cohort slices before promotion, and verify TTFT and TPOT tail-latency SLOs under target concurrency.
- **Cloud Run and GKE cold starts**: Bake or stream verified weights from Artifact Registry or GCS (`run.googleapis.com/gpu-zonal-redundancy-disabled` only when policy permits), set `startup_probe` timeout above load duration, and verify VRAM headroom before raising `--max-model-len`.

```bash
vllm serve <pinned-model-or-path> --revision <sha> --host 127.0.0.1 --port 8000 \
  --max-model-len <N> --gpu-memory-utilization 0.85 --max-num-seqs <N>
```

## Documentation

- [uv PyTorch guide](https://docs.astral.sh/uv/guides/integration/pytorch/)
- [vLLM docs](https://docs.vllm.ai/)
- [Safetensors](https://huggingface.co/docs/safetensors/)
