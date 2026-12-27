import { createRoot } from "react-dom/client";
import { RouterProvider } from "react-router-dom";
import { LocaleProvider, MessageProvider, SoMessageHost, ThemeProvider, createTheme, defineLocale } from "soforge-design";
import "soforge-design/styles.css";
import "./styles/app.css";
import "./styles/order.css";
import "./styles/account.css";
import "./styles/payment.css";
import "./styles/motion.css";
import { AuthProvider } from "./stores/auth";
import { ProfileProvider } from "./stores/profile";
import { router } from "./router";

const guardCareTheme = createTheme({
  name: "guardcare",
  extends: "daylight",
  colors: { primary: "#0E6B5C" },
});
const zhLocale = defineLocale({ locale: "zh-CN" });

createRoot(document.getElementById("root")!).render(
  <ThemeProvider themes={[guardCareTheme]} theme="guardcare" mode="light" storageKey="gc_admin_theme">
    <LocaleProvider locale={zhLocale}>
      <MessageProvider>
        <AuthProvider>
          <ProfileProvider>
            <RouterProvider router={router} />
            <SoMessageHost />
          </ProfileProvider>
        </AuthProvider>
      </MessageProvider>
    </LocaleProvider>
  </ThemeProvider>,
);
