import React from 'react';
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { ServerStatusProvider } from './contexts/ServerStatusContext';
import { AdminLayout } from './layouts/AdminLayout';
import { DashboardPage } from './pages/DashboardPage';
import { GameplayPage } from './pages/GameplayPage';
import { SpawnsPage } from './pages/SpawnsPage';
import { DropsPage } from './pages/DropsPage';
import { ItemsPage } from './pages/ItemsPage';
import { MagicsPage } from './pages/MagicsPage';
import { MonstersPage } from './pages/MonstersPage';
import { NpcsPage } from './pages/NpcsPage';
import { MapsPage } from './pages/MapsPage';
import { TeleportsPage } from './pages/TeleportsPage';
import { ServerPage } from './pages/ServerPage';
import { ScriptsPage } from './pages/ScriptsPage';

export const App: React.FC = () => {
  return (
    <BrowserRouter>
      <ServerStatusProvider>
        <Routes>
          <Route element={<AdminLayout />}>
            <Route path="/" element={<DashboardPage />} />
            <Route path="/gameplay" element={<GameplayPage />} />
            <Route path="/spawns" element={<SpawnsPage />} />
            <Route path="/drops" element={<DropsPage />} />
            <Route path="/items" element={<ItemsPage />} />
            <Route path="/magics" element={<MagicsPage />} />
            <Route path="/monsters" element={<MonstersPage />} />
            <Route path="/npcs" element={<NpcsPage />} />
            <Route path="/maps" element={<MapsPage />} />
            <Route path="/teleports" element={<TeleportsPage />} />
            <Route path="/server" element={<ServerPage />} />
            <Route path="/scripts" element={<ScriptsPage />} />
            <Route path="*" element={<Navigate to="/" replace />} />
          </Route>
        </Routes>
      </ServerStatusProvider>
    </BrowserRouter>
  );
};
