package llm

import "context"

type Generation struct {
	Content string
	Cost    float64
}

func (c *Client) Generate(ctx context.Context, name string, system string, user string, schema map[string]any) (Generation, error) {
	content, cost, err := c.generate(ctx, prompt{name: name, system: system, user: user, schema: schema})
	return Generation{Content: content, Cost: cost}, err
}
