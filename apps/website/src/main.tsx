import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { RouterProvider } from "react-router-dom";
import { LocaleProvider, MessageProvider, SoMessageHost, ThemeProvider, createTheme, defineLocale } from "soforge-design";
import "soforge-design/styles.css";
import "./styles/site.css";
import { router } from "./router";

const guardCareTheme = createTheme({
  name: "guardcare",
  extends: "daylight",
  colors: { primary: "#0E6B5C" },
});
const zhLocale = defineLocale({ locale: "zh-CN" });

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <ThemeProvider themes={[guardCareTheme]} theme="guardcare" mode="light" storageKey="gc_site_theme">
      <LocaleProvider locale={zhLocale}>
        <MessageProvider>
          <RouterProvider router={router} />
          <SoMessageHost />
        </MessageProvider>
      </LocaleProvider>
    </ThemeProvider>
  </StrictMode>,
);
