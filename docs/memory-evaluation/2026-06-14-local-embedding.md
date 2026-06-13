# 本地 embedding 性能评测

## 方法

- 使用 `LocalEmbeddingProvider` 的真实调用边界，覆盖初始化、模型文件落盘和向量推理。
- 默认 smoke 使用 fake provider，不访问网络；设置 `NOCODE_MEMORY_LOCAL_EMBEDDING_EVAL=1` 后使用真实 MiniLM + ONNX Runtime。
- 首次下载耗时只有在评测开始前模型目录为空、结束后目录产生文件时记录；否则视为已命中本地缓存。

## 结果

- 模式：real-minilm-onnx
- 模型目录：/Users/lucheng/.nocode/models/embedding
- 模型身份：onnxruntime|all-MiniLM-L6-v2|1.23.0
- 向量维度：384
- 冷启动初始化：65ms
- 首次下载：0s
- 磁盘占用：129.8 MiB -> 129.8 MiB
- 缓存后推理 p50：31ms
- 缓存后推理 p95：32ms

## 结论

- 该报告用于观察未配置远程 embedding 时，本地 fallback 的启动成本和稳定推理成本。
- 如果切换本地模型、ONNX Runtime 版本或模型目录，应重新生成本报告。
