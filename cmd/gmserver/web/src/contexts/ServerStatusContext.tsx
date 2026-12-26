import React, { createContext, useCallback, useContext, useEffect, useState } from 'react';
import { App } from 'antd';
import { gmApi } from '../api/gm';

interface ServerStatusContextValue {
  account: string;
  connected: boolean | null;
  reloadingAll: boolean;
  setConnectedState: (val: boolean) => void;
  refreshConnection: () => Promise<boolean>;
  reloadAll: () => Promise<void>;
}

const ServerStatusContext = createContext<ServerStatusContextValue>({
  account: 'GM',
  connected: null,
  reloadingAll: false,
  setConnectedState: () => {},
  refreshConnection: async () => false,
  reloadAll: async () => {},
});

export const ServerStatusProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const { message } = App.useApp();
  const [account, setAccount] = useState('GM');
  const [connected, setConnected] = useState<boolean | null>(null);
  const [reloadingAll, setReloadingAll] = useState(false);

  const refreshConnection = useCallback(async (): Promise<boolean> => {
    try {
      const res = await gmApi.getPlayers();
      const online = !!res.connected;
      setConnected(online);
      return online;
    } catch {
      setConnected(false);
      return false;
    }
  }, []);

  useEffect(() => {
    let active = true;
    gmApi
      .me()
      .then((res) => {
        if (active && res.account) setAccount(res.account);
      })
      .catch(() => {});

    void refreshConnection();
    const timer = window.setInterval(() => {
      void refreshConnection();
    }, 20000);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, [refreshConnection]);

  const reloadAll = useCallback(async () => {
    setReloadingAll(true);
    try {
      await gmApi.reload('all');
      message.success('全部配置与 Lua 脚本已热重载生效');
      setConnected(true);
    } catch (err) {
      message.error(`热重载失败：${(err as Error).message}`);
    } finally {
      setReloadingAll(false);
    }
  }, [message]);

  return (
    <ServerStatusContext.Provider
      value={{
        account,
        connected,
        reloadingAll,
        setConnectedState: setConnected,
        refreshConnection,
        reloadAll,
      }}
    >
      {children}
    </ServerStatusContext.Provider>
  );
};

export function useServerStatus() {
  return useContext(ServerStatusContext);
}
