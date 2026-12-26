import React from 'react';
import ReactDOM from 'react-dom/client';
import { App as AntdApp, ConfigProvider } from 'antd';
import zhCN from 'antd/locale/zh_CN';
import { App } from './App';
import './styles/global.css';

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <ConfigProvider
      locale={zhCN}
      theme={{
        token: {
          colorPrimary: '#2563eb',
          colorSuccess: '#10b981',
          colorWarning: '#f59e0b',
          colorError: '#ef4444',
          colorInfo: '#2563eb',
          colorBgLayout: '#f4f6f9',
          colorBgContainer: '#ffffff',
          colorBorder: '#e2e8f0',
          colorBorderSecondary: '#edf1f7',
          colorText: '#0f172a',
          colorTextSecondary: '#475569',
          colorTextTertiary: '#64748b',
          borderRadius: 8,
          borderRadiusSM: 6,
          borderRadiusLG: 10,
          fontSize: 13.5,
          controlHeight: 34,
          controlHeightSM: 28,
          boxShadowTertiary: '0 1px 2px rgba(15, 23, 42, 0.04)',
          fontFamily:
            '-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif',
        },
        components: {
          Layout: {
            siderBg: '#0f172a',
            headerBg: '#ffffff',
            bodyBg: '#f4f6f9',
            headerHeight: 56,
          },
          Menu: {
            darkItemBg: '#0f172a',
            darkSubMenuItemBg: '#0b1120',
            darkItemHoverBg: 'rgba(255, 255, 255, 0.07)',
            darkItemSelectedBg: '#2563eb',
            darkItemColor: 'rgba(226, 232, 240, 0.78)',
            darkItemHoverColor: '#ffffff',
            darkItemSelectedColor: '#ffffff',
            darkGroupTitleColor: 'rgba(148, 163, 184, 0.65)',
            itemBorderRadius: 7,
            itemMarginInline: 10,
            itemHeight: 36,
          },
          Card: {
            headerBg: '#ffffff',
            headerFontSizeSM: 14,
            headerHeightSM: 44,
            paddingLG: 18,
          },
          Table: {
            headerBg: '#f8fafc',
            headerColor: '#334155',
            headerSplitColor: '#e2e8f0',
            borderColor: '#edf1f7',
            rowHoverBg: '#f8fafc',
            cellPaddingBlockSM: 8,
            cellPaddingInlineSM: 10,
          },
          Tabs: {
            titleFontSize: 14,
            horizontalMargin: '0 0 14px 0',
          },
          Button: {
            primaryShadow: '0 1px 2px rgba(37, 99, 235, 0.25)',
          },
          Tag: {
            borderRadiusSM: 5,
          },
        },
      }}
    >
      <AntdApp>
        <App />
      </AntdApp>
    </ConfigProvider>
  </React.StrictMode>,
);
