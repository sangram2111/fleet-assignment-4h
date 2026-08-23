import { BrowserRouter, Routes, Route, Navigate } from "react-router-dom";
import TripsPage from "./pages/TripsPage";
import TripDetailPage from "./pages/TripDetailPage";
import "./App.css";

function App() {
  return (
    <BrowserRouter>
      <div className="app">
        <header className="app-header">
          <h2>Fleet Safety Dashboard</h2>
        </header>
        <main className="app-main">
          <Routes>
            <Route path="/trips" element={<TripsPage />} />
            <Route path="/trips/:id" element={<TripDetailPage />} />
            <Route path="*" element={<Navigate to="/trips" replace />} />
          </Routes>
        </main>
      </div>
    </BrowserRouter>
  );
}

export default App;
