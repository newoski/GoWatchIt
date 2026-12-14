// src/App.tsx
import { BrowserRouter as Router, Routes, Route, Navigate } from "react-router-dom"
import { useShowDashboard } from "./lib/showDashboard"
import { ThemeProvider } from "./components/ThemeProvider"
import { AppLayout } from "./components/layout/AppLayout"
import { Dashboard } from "./pages/Dashboard"
import ConfigurationPage from "./pages/ConfigurationPage"
import Logs from "./pages/Logs"
import BeqMatches from "./pages/BeqMatches"
import BeqReview from "./pages/BeqReview"
import BeqOverrides from "./pages/BeqOverrides"
import Logic from "./pages/Logic"
import ActiveMovie from "./pages/ActiveMovie"
import { ToastContextProvider } from "./components/providers/toast";

function App() {
  const showDashboard = useShowDashboard();
  return (
    <ThemeProvider defaultTheme="dark">
      <Router>
        <ToastContextProvider>
          <AppLayout>
            <Routes>
              <Route path="/" element={showDashboard === false ? <Navigate to="/configuration" replace /> : showDashboard ? <Dashboard /> : null} />
              <Route path="/configuration" element={<ConfigurationPage />} />
              <Route path="/active" element={<ActiveMovie />} />
              <Route path="/matches" element={<BeqMatches />} />
              <Route path="/review" element={<BeqReview />} />
              <Route path="/overrides" element={<BeqOverrides />} />
              <Route path="/fixes" element={<Navigate to="/overrides" replace />} />
              <Route path="/logic" element={<Logic />} />
              <Route path="/logs" element={<Logs />} />
            </Routes>
          </AppLayout>
        </ToastContextProvider>
      </Router>
    </ThemeProvider>
  )
}

export default App