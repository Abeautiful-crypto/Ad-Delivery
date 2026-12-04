// Package engine 是竞价引擎的纯函数集合。
//
// 硬约束（.agent/backend/constraints.md §1）：
//   - 不依赖 internal/store 或 internal/service；
//   - 不做网络请求、不读写全局可变状态；
//   - 相同输入必须得到相同输出，便于单测覆盖与评测集复现。
package engine
