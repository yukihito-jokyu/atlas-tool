import "./seiten.css";
import "./app.css";
import "./frame.css";
import "./state-view.css";
import "./projects.css";
import "./project-add.css";
import "./analyzing.css";
import "./analyze-error.css";
import "./connections.css";
import "./file-tree.css";
import "./code-view.css";
import "./file-map.css";
import "./function-map.css";
import "./call-tree.css";
import "./place-list.css";
import "./map-zoom.css";
import "./overview.css";
import "./changes.css";
import "./entry.css";
import "./changes-map.css";
import "./changed-files.css";
import "./report.css";
import "./hotspots.css";
import "./tour.css";
import "./rules.css";
import "./copy-button.css";
import "./search.css";
import "./settings.css";
import "./toast.css";
import "./rules-example.css";

import { StrictMode } from "react";
import { createRoot } from "react-dom/client";

import { App } from "./app";
import { applyTheme, followOtherTabs } from "./theme";
import { ToastView } from "./toast-view";

// 中身を描く前に明暗を決め、描いた後に色が替わるのを防ぐ
applyTheme();
followOtherTabs();

const rootElement = document.querySelector("#root");
if (rootElement === null) {
  throw new Error("atlas: #root is missing");
}

createRoot(rootElement).render(
  <StrictMode>
    <App />
    <ToastView />
  </StrictMode>,
);
