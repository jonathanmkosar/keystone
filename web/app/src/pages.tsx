import { Link } from "react-router";

// The list of every chat is the table in ManageChats.tsx (P4-06).
export { Chats } from "./ManageChats";

export function Missing() {
  return (
    <div className="home">
      <h1 className="page-title">Page not found</h1>
      <p className="quiet">Nothing lives at this address.</p>
      <Link to="/" className="button">
        Back to the start
      </Link>
    </div>
  );
}
