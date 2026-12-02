package crawl

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"

	"github.com/huli66/juejin-reader/internal/juejin"
)

// ErrNotFound 表示请求的资源不存在
var ErrNotFound = errors.New("资源不存在")

// Book 是 API 返回的书籍信息
type Book struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	SavedSections int    `json:"saved_sectins"`
}

// SectionSummary 是目录和搜索结果中的章节信息
type SectionSummary struct {
	BookID string `json:"book_id"`
	ID     string `json:"id"`
	Index  int    `json:"index"`
	Title  string `json:"string"`
}

// Section 是包含正文和评论的章节详情
type Section struct {
	SectionSummary
	Markdown string           `json:"markdown"`
	Comments []juejin.Comment `json:"comments"`
}

// SQLiteReader 查询爬虫生成的数据库
type SQLiteReader struct {
	db *sql.DB
}

// OpenSQLiteReader 只读打开已有数据库，不创建文件或登记书籍
func OpenSQLiteReader(ctx context.Context, dbPath string) (*SQLiteReader, error) {
	absPath, err := filepath.Abs(dbPath)
	if err != nil {
		return nil, err
	}

	query := url.Values{}
	query.Set("mode", "ro")
	query.Add("_pragma", "busy_timeout(5000)")

	dsn := (&url.URL{
		Scheme:   "file",
		Path:     filepath.ToSlash(absPath),
		RawQuery: query.Encode(),
	}).String()

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetConnMaxIdleTime(1)

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, sqliteOpError(ctx, "打开数据库", err)
	}
	return &SQLiteReader{db: db}, nil
}

// Close 关闭查询连接
func (s *SQLiteReader) Close() error {
	return s.db.Close()
}

// ListBooks 返回书籍和已保存的章节数量
func (s *SQLiteReader) ListBooks(ctx context.Context) ([]Book, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT b.booklet_id, b.title, COUNT(s.section_id)
		FROM books AS b
		LEFT JOIN sections AS s ON s.booklet_id = b.booklet_id
		GROUP BY b.booklet_id, b.title
		ORDER BY b.booklet_id
	`)
	if err != nil {
		return nil, sqliteOpError(ctx, "查询书籍", err)
	}
	defer func() { _ = rows.Close() }()

	books := make([]Book, 0)
	for rows.Next() {
		var book Book
		if err := rows.Scan(
			&book.ID,
			&book.Title,
			&book.SavedSections,
		); err != nil {
			return nil, fmt.Errorf("读取书籍： %w", err)
		}
		books = append(books, book)
	}
	if err := rows.Err(); err != nil {
		return nil, sqliteOpError(ctx, "遍历书籍", err)
	}

	return books, nil
}

// ListSections 返回某本书已保存的章节目录
func (s *SQLiteReader) ListSections(
	ctx context.Context,
	bookID string,
) ([]SectionSummary, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx,
		"SELECT EXISTS(SELECT 1 FROM books WHERE booklet_id = ?)",
		bookID,
	).Scan(&exists)
	if err != nil {
		return nil, sqliteOpError(ctx, "查询书籍是否存在", err)
	}
	if !exists {
		return nil, fmt.Errorf("书籍 %s: %w", bookID, ErrNotFound)
	}

	return s.querySections(ctx, `
		SELECT booklet_id, section_id, section_index, title
		FROM sections
		WHERE booklet_id = ?
		ORDER BY section_index, section_id`, bookID)
}

// GetSection 返回指定书籍下的章节详情
func (s *SQLiteReader) GetSection(
	ctx context.Context,
	bookID, sectionID string,
) (Section, error) {
	var section Section
	var commentsJSON string

	err := s.db.QueryRowContext(ctx, `
		SELECT booklet_id, section_id, section_index, title, markdown, comments_json
		FROM sections
		WHERE booklet_id = ? AND section_id = ?
		`, bookID, sectionID).Scan(
		&section.BookID,
		&section.ID,
		&section.Index,
		&section.Title,
		&section.Markdown,
		&commentsJSON,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return Section{}, fmt.Errorf("章节 %s/%s: %w", bookID, sectionID, ErrNotFound)
	}
	if err != nil {
		return Section{}, sqliteOpError(ctx, "查询章节详情", err)
	}
	if err := json.Unmarshal(
		[]byte(commentsJSON),
		&section.Comments,
	); err != nil {
		return Section{}, fmt.Errorf("解析章节评论: %w", err)
	}
	if section.Comments == nil {
		section.Comments = make([]juejin.Comment, 0)
	}
	return section, nil
}

// SearchSections 按标题和正文搜索；bookID 为空时搜索所有书籍
func (s *SQLiteReader) SearchSections(
	ctx context.Context,
	q, bookID string,
	limit, offset int,
) ([]SectionSummary, error) {
	return s.querySections(ctx, `
		SELECT booklet_id, section_id, section_index, title
		FROM sections
		WHERE (? = '' OR booklet_id = ?)
			AND (instr(title, ?) > 0 OR instr(markdown, ?) > 0)
		ORDER BY booklet_id, section_index, section_id
		LIMIT ? OFFSET ?
		`, bookID, bookID, q, q, limit, offset)
}

func (s *SQLiteReader) querySections(
	ctx context.Context,
	query string,
	args ...any,
) ([]SectionSummary, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, sqliteOpError(ctx, "查询章节列表", err)
	}
	defer func() { _ = rows.Close() }()

	sections := make([]SectionSummary, 0)
	for rows.Next() {
		var section SectionSummary
		if err := rows.Scan(
			&section.BookID,
			&section.ID,
			&section.Index,
			&section.Title,
		); err != nil {
			return nil, fmt.Errorf("读取章节: %w", err)
		}
		sections = append(sections, section)
	}
	if err := rows.Err(); err != nil {
		return nil, sqliteOpError(ctx, "遍历章节", err)
	}
	return sections, nil
}
