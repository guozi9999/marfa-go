import React from 'react';
import { Card } from 'antd';

interface KpiCardProps {
  title: string;
  value: React.ReactNode;
  sub?: React.ReactNode;
  icon: React.ReactNode;
  tone?: 'blue' | 'emerald' | 'amber' | 'rose' | 'slate';
  valueColor?: string;
}

export const KpiCard: React.FC<KpiCardProps> = ({
  title,
  value,
  sub,
  icon,
  tone = 'blue',
  valueColor,
}) => {
  return (
    <Card size="small" className="kpi-card" styles={{ body: { padding: '14px 16px' } }}>
      <div className="kpi-card-inner">
        <div style={{ minWidth: 0 }}>
          <div className="kpi-label">{title}</div>
          <div className="kpi-value" style={valueColor ? { color: valueColor } : undefined}>
            {value}
          </div>
          {sub && <div className="kpi-sub">{sub}</div>}
        </div>
        <div className={`kpi-icon-box kpi-icon-${tone}`}>{icon}</div>
      </div>
    </Card>
  );
};
