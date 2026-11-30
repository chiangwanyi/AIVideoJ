package comfy

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

// 文生图工作流：Qwen-Image 2.1 Turbo（8 步），从 ComfyUI 里那份
// 「Qwen2.1-拆分-05-文生图」导出成 API 格式后固化在这里。
//
// 只保留真正参与计算的节点：Note / Label / rgthree 的 Seed / easy showAnything
// 这些纯 UI 节点在导出时已经去掉，提示词直连到 TextEncodeQwenImage21。
// 因此这里的节点 id 是**模板内的稳定坐标**，改模板时必须同步改下面的常量。
//
//go:embed workflows/qwen_t2i.json
var qwenT2ITemplate []byte

const (
	nodePrompt    = "500" // PrimitiveStringMultiline：用户写的画面描述
	nodeEncode    = "493" // TextEncodeQwenImage21：正向 / 负向提示词
	nodeNoise     = "484" // RandomNoise：种子
	nodeRes       = "498" // ResolutionSelector：画幅 + 像素总量
	nodeSwitch    = "486" // ComfySwitchNode：提示词优化开关（on_true=模型改写，on_false=原文）
	nodeSaveImage = "479" // SaveImage：输出文件名前缀
)

// AspectRatios 是 ComfyUI ResolutionSelector 的选项，取不到 /object_info 时用它兜底。
var AspectRatios = []string{
	"1:1 (Square)",
	"2:3 (Portrait Photo)",
	"3:2 (Photo)",
	"3:4 (Portrait Standard)",
	"4:3 (Standard)",
	"9:16 (Portrait Widescreen)",
	"16:9 (Widescreen)",
	"21:9 (Ultrawide)",
}

// Params 是一次文生图请求的全部可调项。
type Params struct {
	Prompt         string  `json:"prompt"`
	NegativePrompt string  `json:"negativePrompt"`
	AspectRatio    string  `json:"aspectRatio"`
	Megapixels     float64 `json:"megapixels"`
	Seed           int64   `json:"seed"`
	EnhancePrompt  bool    `json:"enhancePrompt"`
}

func (p *Params) normalize() error {
	p.Prompt = strings.TrimSpace(p.Prompt)
	if p.Prompt == "" {
		return fmt.Errorf("提示词不能为空")
	}
	if p.AspectRatio == "" {
		p.AspectRatio = "3:4 (Portrait Standard)"
	}
	if p.Megapixels == 0 {
		p.Megapixels = 1
	}
	if p.Megapixels < 0.1 || p.Megapixels > 16 {
		return fmt.Errorf("像素总量必须在 0.1 - 16 MP 之间")
	}
	if p.Seed < 0 {
		p.Seed = 0
	}
	return nil
}

// Build 按参数克隆一份模板。每次请求都从原始字节反序列化，
// 避免多个请求共享同一张 map 然后互相踩。
func Build(p Params) (map[string]any, error) {
	if err := p.normalize(); err != nil {
		return nil, err
	}

	var graph map[string]any
	if err := json.Unmarshal(qwenT2ITemplate, &graph); err != nil {
		return nil, fmt.Errorf("工作流模板损坏: %w", err)
	}

	prompt, ok := nodeInputs(graph, nodePrompt)
	if !ok {
		return nil, fmt.Errorf("模板缺少节点 %s", nodePrompt)
	}
	prompt["value"] = p.Prompt

	encode, ok := nodeInputs(graph, nodeEncode)
	if !ok {
		return nil, fmt.Errorf("模板缺少节点 %s", nodeEncode)
	}
	encode["negative_prompt"] = p.NegativePrompt

	noise, ok := nodeInputs(graph, nodeNoise)
	if !ok {
		return nil, fmt.Errorf("模板缺少节点 %s", nodeNoise)
	}
	noise["noise_seed"] = p.Seed

	res, ok := nodeInputs(graph, nodeRes)
	if !ok {
		return nil, fmt.Errorf("模板缺少节点 %s", nodeRes)
	}
	res["aspect_ratio"] = p.AspectRatio
	res["megapixels"] = p.Megapixels

	sw, ok := nodeInputs(graph, nodeSwitch)
	if !ok {
		return nil, fmt.Errorf("模板缺少节点 %s", nodeSwitch)
	}
	sw["switch"] = p.EnhancePrompt

	return graph, nil
}

func nodeInputs(graph map[string]any, id string) (map[string]any, bool) {
	node, ok := graph[id].(map[string]any)
	if !ok {
		return nil, false
	}
	inputs, ok := node["inputs"].(map[string]any)
	return inputs, ok
}
