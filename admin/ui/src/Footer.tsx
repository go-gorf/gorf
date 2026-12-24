// The line at the foot of every page gorf serves.
export function Footer() {
  return (
    <footer className="footer">
      <span>
        Powered by <a href="https://github.com/go-gorf/gorf">gorf</a>, a Django inspired REST framework for Go
      </span>
      <span className="footer-links">
        <a href="https://go-gorf.github.io/gorf/">Documentation</a>
        <a href="https://github.com/go-gorf/gorf">GitHub</a>
      </span>
    </footer>
  );
}
