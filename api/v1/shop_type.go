package v1

import "life-mall/internal/model"

type (
	QueryTypeListResp struct {
		Response
		Data []*model.User `json:"data"`
	}
)
