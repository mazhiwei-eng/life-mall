package v1

import "life-mall/internal/model"

type (
	QueryMyBlogResp struct {
		Response
		Data []model.Blog `json:"data"`
	}
)

type (
	QueryHotBlogResp struct {
		Response
		Data []model.Blog `json:"data"`
	}
)

type (
	QueryBlogByIDResp struct {
		Response
		Data *model.Blog `json:"data"`
	}
)

type (
	QueryBlogByUserIDResp struct {
		Response
		Data []*model.Blog `json:"data"`
	}
)

type (
	ScrollResult[T any] struct {
		List    []*T   `json:"list"`
		MinTime int64  `json:"minTime"`
		Offset  int    `json:"offset"`
		LastID  uint64 `json:"lastId"`
	}
	QueryBlogOfFollowResp[T any] struct {
		Response
		Data ScrollResult[T] `json:"data"`
	}
)
