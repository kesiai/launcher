import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "../bindings/github.com/wailsapp/wails/v3/internal/eventcreate";
import App from "./App";

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>
);
