import { useEffect, useState } from "react";
import { api, type Book } from "./api";


export default function App() {
  const [books, setBooks] = useState<Book[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')

  useEffect(() => {
    const controller = new AbortController()

    api.listBooks(controller.signal)
      .then((result) => {
        if (!controller.signal.aborted) {
          setBooks(result.items)
        }
      })
      .catch((err: unknown) => {
        if (!controller.signal.aborted) {
          setError(
            err instanceof Error ? err.message : '加载失败'
          )
        }
      })
      .finally(() => {
        if (!controller.signal.aborted) {
          setLoading(false)
        }
      })

    return () => controller.abort()
  }, [])

  if (loading) {
    return <p>loading...</p>
  }
  if (error) {
    return <p role="alert">{error}</p>
  }

  return (
    <main>
      <h1>我的小册 共 {books.length} 本</h1>
      {books.length === 0 ? (
        <p>暂无数据</p>
          ) : (
          <ul>
            {books.map((book) => (
              <li key={book.id}>
                <strong>{book.title}</strong>
                <span> 已保存 {book.saved_sections} 章</span>
              </li>
            ))}
          </ul>
      )}
    </main>
  )
}
