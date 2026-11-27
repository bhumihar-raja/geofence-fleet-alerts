import { Navigate, Route, Routes } from "react-router-dom";
import { AlertRulesPage } from "./pages/AlertRules";
import { GeofencesPage } from "./pages/Geofences";
import { LiveOperationsPage } from "./pages/LiveOperations";
import { VehiclesPage } from "./pages/Vehicles";
import { ViolationsPage } from "./pages/Violations";

export function App() {
  return (
    <Routes>
      <Route path="/" element={<LiveOperationsPage />} />
      <Route path="/geofences" element={<GeofencesPage />} />
      <Route path="/vehicles" element={<VehiclesPage />} />
      <Route path="/alerts" element={<AlertRulesPage />} />
      <Route path="/violations" element={<ViolationsPage />} />
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  );
}
