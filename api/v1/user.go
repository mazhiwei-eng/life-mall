package v1

import "time"

type (
	SendCodeReq struct {
		Phone string `form:"phone" binding:"required"`
	}
)

type (
	LoginReq struct {
		Phone    string  `json:"phone" example:"13456789001" binding:"required"`
		Code     string  `json:"code" example:"123456"`
		Password *string `json:"password" example:""`
	}
	// DemoLoginReq 访客体验登录请求。
	//   - mode = "guest"：一键生成独立体验访客账号（推荐）
	//   - mode = "preset"：登录预置达人账号，accountKey 白名单：keke / xiaoyu / keaiduo
	DemoLoginReq struct {
		Mode       string `json:"mode" example:"guest"`
		AccountKey string `json:"accountKey" example:"keke"`
	}
	LoginRespData struct {
		Token  string      `json:"token"`
		User   *SimpleUser `json:"user,omitempty"`
		IsDemo bool        `json:"isDemo,omitempty"`
		// HttpOnly Cookie only: never serialize refresh credentials into JSON.
		RefreshToken     string    `json:"-"`
		RefreshExpiresAt time.Time `json:"-"`
	}
	LoginResp struct {
		Response
		Data LoginRespData `json:"data"`
	}
)

type (
	SimpleUser struct {
		ID       *uint64 `json:"id" redis:"id"`
		NickName *string `json:"nickName" redis:"nickName"`
		Icon     *string `json:"icon" redis:"icon"`
	}
	MeResp struct {
		Response
		Data SimpleUser `json:"data"`
	}
)
