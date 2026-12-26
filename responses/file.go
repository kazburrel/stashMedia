package responses

import (
	"fmt"
	"mime"
	"net/http"

	"go.laravel.com/web"

	"app/artifacts"
)

func File(r *web.Request, file artifacts.File, save bool, name string) *web.Response {
	r.AfterResponse(func() { _ = file.Content.Close() })
	response := web.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		w.Header().Set("Cache-Control", "private, no-cache, must-revalidate")
		w.Header().Set("ETag", fmt.Sprintf(`"%x-%x"`, file.Modified.UnixNano(), file.Size))
		http.ServeContent(w, request, file.Name, file.Modified, file.Content)
	}))(r).WithHeader("X-Content-Type-Options", "nosniff")
	if save {
		response = response.WithHeader("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	}
	return response
}
