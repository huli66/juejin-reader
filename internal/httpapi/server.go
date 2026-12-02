// Package httpapi 提供书籍查询的 HTTP 接口
package httpapi

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/huli66/juejin-reader/internal/crawl"
)

// Reader 描述 HTTP 层需要的查询能力
type Reader interface {
	ListBooks(context.Context) ([]crawl.Book, error)
	ListSections(context.Context, string) ([]crawl.SectionSummary, error)
	GetSection(context.Context, string, string) (crawl.Section, error)
	SearchSections(
		context.Context, string, string, int, int,
	) ([]crawl.SectionSummary, error)
}

type api struct {
	reader Reader
}

// NewHandler 创建路由和中间件
func NewHandler(reader Reader) http.Handler {
	a := &api{reader: reader}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/books", a.listBooks)
	mux.HandleFunc("GET /api/books/{bookID}/sections", a.listSections)
	mux.HandleFunc(
		"GET /api/books/{bookID}/sections/{sectionID}",
		a.getSection,
	)
	mux.HandleFunc("GET /api/search", a.search)

	return withLogging(withTimeout(mux, 5*time.Second))
}

func (a *api) listBooks(w http.ResponseWriter, r *http.Request) {
	books, err := a.reader.ListBooks(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": books})
}

// 每次都要把 w 和 r 传来传去，好麻烦
func (a *api) listSections(w http.ResponseWriter, r *http.Request) {
	sections, err := a.reader.ListSections(
		r.Context(),
		r.PathValue("bookID"),
	)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": sections})
}

// 为什么 r 要用指针，w 不需要，而且，这些方法，被依赖的反而写在下面，
// 是否不合适，不方便书写理解和阅读
func (a *api) getSection(w http.ResponseWriter, r *http.Request) {
	section, err := a.reader.GetSection(
		r.Context(),
		r.PathValue("bookID"),
		r.PathValue("sectionID"),
	)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, section)
}

func (a *api) search(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "q 不能为空",
		})
		return
	}

	limit, err := queryInt(r, "limit", 20, 1, 100)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": err.Error(),
		})
		return
	}
	offset, err := queryInt(r, "offset", 0, 0, 0)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			// Error 接口就是为了在这种时候直接字符串展示的吗
			"error": err.Error(),
		})
		return
	}

	sections, err := a.reader.SearchSections(
		r.Context(),
		q,
		r.URL.Query().Get("book_id"),
		limit,
		offset,
	)
	if err != nil {
		writeError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items":  sections,
		"limit":  limit,
		"offset": offset,
	})
}

// 是因为直接读取的参数都是字符串吗，不能简单转换为数字，必须校验
func queryInt(
	r *http.Request,
	name string,
	fallback, minValue, maxValue int,
) (int, error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return fallback, nil
	}

	n, err := strconv.Atoi(raw)
	if err != nil || n < minValue || (maxValue > 0 && n > maxValue) {
		return 0, fmt.Errorf("%s 参数无效", name)
	}
	return n, nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	// 先编码，再发送状态码，避免编码失败后无法改成 500，为什么
	// json 和 json/v2 两个包有什么区别，很多同名方法
	data, err := json.Marshal(value)
	if err != nil {
		log.Printf("编码响应失败: %v", err)
		status = http.StatusInternalServerError
		data = []byte(`{"error":"服务器内部错误"}`)
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if _, err := w.Write(append(data, '\n')); err != nil {
		log.Printf("发送响应失败: %v", err)
	}
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, context.Canceled):
		// 请求已被取消，停止处理
		return
	case errors.Is(err, context.DeadlineExceeded):
		writeJSON(w, http.StatusGatewayTimeout, map[string]string{
			"error": "查询超时",
		})
	case errors.Is(err, crawl.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{
			"error": "资源不存在",
		})
	default:
		log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "服务器内部错误",
		})
	}
}

// 下面两个方法的作用
func withTimeout(next http.Handler, timeout time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		defer func() {
			log.Printf(
				"%s %s 耗时 %s",
				r.Method,
				r.URL.Path,
				time.Since(start),
			)
		}()

		// 这句什么意思
		next.ServeHTTP(w, r)
	})
}
