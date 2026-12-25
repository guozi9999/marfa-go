import React from 'react';
import { Space, Tag, Typography } from 'antd';
import { CheckCircleOutlined, ClockCircleOutlined, EditOutlined } from '@ant-design/icons';

interface PageHeaderProps {
  title: string;
  description?: React.ReactNode;
  dirty?: boolean;
  dirtyLabel?: string;
  applied?: boolean | null;
  extra?: React.ReactNode;
}

export const PageHeader: React.FC<PageHeaderProps> = ({
  title,
  description,
  dirty,
  dirtyLabel = '有未保存修改',
  applied,
  extra,
}) => {
  return (
    <div className="page-header-row">
      <div className="page-header-main">
        <Space align="center" size={8} wrap>
          <Typography.Title level={3} className="page-title">
            {title}
          </Typography.Title>
          {dirty && (
            <Tag color="processing" icon={<EditOutlined />} style={{ margin: 0 }}>
              {dirtyLabel}
            </Tag>
          )}
          {!dirty && applied === true && (
            <Tag color="success" icon={<CheckCircleOutlined />} style={{ margin: 0 }}>
              已热生效
            </Tag>
          )}
          {!dirty && applied === false && (
            <Tag color="warning" icon={<ClockCircleOutlined />} style={{ margin: 0 }}>
              已落盘 · 待开服读取
            </Tag>
          )}
        </Space>
        {description && <Typography.Paragraph className="page-desc">{description}</Typography.Paragraph>}
      </div>
      {extra && <div className="page-header-actions">{extra}</div>}
    </div>
  );
};
