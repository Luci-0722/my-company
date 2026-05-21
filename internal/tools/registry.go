package tools

// StaticRegistry 是一个不可变的简单工具注册表。
type StaticRegistry struct {
	tools map[string]Tool
}

// NewStaticRegistry 根据工具列表创建注册表。
func NewStaticRegistry(items ...Tool) StaticRegistry {
	registry := StaticRegistry{tools: make(map[string]Tool, len(items))}
	for _, item := range items {
		if item == nil {
			continue
		}
		registry.tools[item.Spec().Name] = item
	}
	return registry
}

// With 返回追加工具后的新注册表。
func (r StaticRegistry) With(items ...Tool) StaticRegistry {
	out := StaticRegistry{tools: make(map[string]Tool, len(r.tools)+len(items))}
	for name, tool := range r.tools {
		out.tools[name] = tool
	}
	for _, item := range items {
		if item == nil {
			continue
		}
		out.tools[item.Spec().Name] = item
	}
	return out
}

// List 返回所有已注册工具的规格。
func (r StaticRegistry) List() []Spec {
	specs := make([]Spec, 0, len(r.tools))
	for _, tool := range r.tools {
		specs = append(specs, tool.Spec())
	}
	return specs
}

// Get 根据名称返回工具。
func (r StaticRegistry) Get(name string) (Tool, bool) {
	tool, ok := r.tools[name]
	return tool, ok
}
