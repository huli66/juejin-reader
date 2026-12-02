export interface Book {
  id: string;
  title: string;
  saved_sections: number;
}

export interface SectionSummary {
  book_id: string
  id: string
  index: number
  title: string
}

// 这里先声明阅读页面会使用的详情字段。
export interface Section extends SectionSummary {
  markdown: string
}

export interface ListResult<T> {
  items: T[]
}

export interface SearchResult extends ListResult<SectionSummary> {
  limit: number
  offset: number
}

interface SearchOptions {
  bookId?: string
  limit?: number
  offset?: number
  signal?: AbortSignal
}

async function request<T>(
  path: string,
  signal?: AbortSignal
): Promise<T> {
  const response = await fetch(`/api${path}`, { signal })

  if (!response.ok) {
    const body = (await response.json().catch(() => null)) as {
      error?: unknown
    } | null
    const message = typeof body?.error === 'string' ? body.error : `请求失败：HTTP ${response.status}`
    throw new Error(message)
  }
  return response.json() as Promise<T>
}

export const api = {
  listBooks(signal?: AbortSignal) {
    return request<ListResult<Book>>('/books', signal)
  },
  listSections(bookId: string, signal?: AbortSignal) {
      return request<ListResult<SectionSummary>>(
        `/books/${encodeURIComponent(bookId)}/sections`,
        signal,
      )
    },

    getSection(
      bookId: string,
      sectionId: string,
      signal?: AbortSignal,
    ) {
      return request<Section>(
        `/books/${encodeURIComponent(bookId)}/sections/${encodeURIComponent(sectionId)}`,
        signal,
      )
    },

    search(q: string, options: SearchOptions = {}) {
      const params = new URLSearchParams({
        q,
        limit: String(options.limit ?? 20),
        offset: String(options.offset ?? 0),
      })

      if (options.bookId) {
        params.set('book_id', options.bookId)
      }

      return request<SearchResult>(
        `/search?${params.toString()}`,
        options.signal,
      )
    },
}
