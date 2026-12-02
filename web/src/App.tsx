import { useEffect, useState } from "react";
import { api, type Book, type Section, type SectionSummary } from "./api";

export default function App() {
  const [books, setBooks] = useState<Book[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const [sections, setSections] = useState<SectionSummary[]>([]);
  const [showSection, setShowSection] = useState<Section>();

  useEffect(() => {
    const controller = new AbortController();

    api
      .listBooks(controller.signal)
      .then((result) => {
        if (!controller.signal.aborted) {
          setBooks(result.items);
        }
      })
      .catch((err: unknown) => {
        if (!controller.signal.aborted) {
          setError(err instanceof Error ? err.message : "加载失败");
        }
      })
      .finally(() => {
        if (!controller.signal.aborted) {
          setLoading(false);
        }
      });

    return () => controller.abort();
  }, []);

  const onBookClick = async (bookId: string) => {
    const { items } = await api.listSections(bookId);
    setSections(items);
  };

  const onSectionClick = async (bookId: string, sectionId: string) => {
    const s = await api.getSection(bookId, sectionId);
    setShowSection(s);
  };

  const onSearch = async () => {
    const keyword =
      (document.querySelector("#search") as HTMLInputElement).value ?? "";
    const { items } = await api.search(keyword, {
      limit: 10,
      offset: 0,
    });
    setSections(items);
  };

  if (loading) {
    return <p>loading...</p>;
  }
  if (error) {
    return <p role="alert">{error}</p>;
  }

  return (
    <main>
      <h1>我的小册 共 {books.length} 本</h1>
      {books.length === 0 ? (
        <p>暂无数据</p>
      ) : (
        <ul>
          {books.map((book) => (
            <li key={book.id} onClick={() => onBookClick(book.id)}>
              <strong>{book.title}</strong>
              <span> 已保存 {book.saved_sections} 章</span>
            </li>
          ))}
        </ul>
      )}
      <p></p>
      <p>
        <input id="search"></input>
        <button onClick={onSearch}>search</button>
      </p>
      <h2>章节</h2>
      <p>共{sections.length}章</p>
      <div>
        {sections.length === 0 ? (
          <div>no sections</div>
        ) : (
          <ul>
            {sections.map((s) => (
              <li id={s.id} onClick={() => onSectionClick(s.book_id, s.id)}>
                {s.title}
              </li>
            ))}
          </ul>
        )}
      </div>
      <h2>markdown</h2>
      <p>{showSection?.markdown ?? ""}</p>
    </main>
  );
}
