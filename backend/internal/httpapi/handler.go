package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/bukahou/melete/backend/internal/api"
)

// NewHandler 把 Server 接到契约生成的路由上。
//
// ⛔ 不用生成层默认的出错处理：它把错误原文写进 500 的回答，里面可能有数据库的报错。原因在各处理函数里已经记过日志。
func NewHandler(s *Server) api.ServerInterface { return newStrictHandler(s) }

func newStrictHandler(s api.StrictServerInterface) api.ServerInterface {
	return api.NewStrictHandlerWithOptions(s, nil, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			http.Error(w, err.Error(), http.StatusBadRequest) // 请求怎么不合法，只关乎他自己交来的东西
		},
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, _ error) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(api.Error{Message: temporarilyUnavailable.in(r.Context())})
		},
	})
}
