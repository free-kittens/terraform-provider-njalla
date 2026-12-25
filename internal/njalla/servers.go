package njalla

import "context"

// ListServerTypes returns the server types that can be ordered, such as
// "njalla1". Njalla returns names only: no sizes or prices.
func (c *Client) ListServerTypes(ctx context.Context) ([]string, error) {
	var res struct {
		Types []string `json:"types"`
	}
	if err := c.Call(ctx, "list-server-types", struct{}{}, &res); err != nil {
		return nil, err
	}
	return res.Types, nil
}

// ListServerImages returns the operating system images a server can be
// installed with, such as "debian13". "empty" means no operating system.
func (c *Client) ListServerImages(ctx context.Context) ([]string, error) {
	var res struct {
		Images []string `json:"images"`
	}
	if err := c.Call(ctx, "list-server-images", struct{}{}, &res); err != nil {
		return nil, err
	}
	return res.Images, nil
}
