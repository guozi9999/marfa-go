import React, { useMemo } from 'react';
import { AutoComplete, Button, InputNumber, Space, Table, Tag, Tooltip, Typography } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { DeleteOutlined, RollbackOutlined, UndoOutlined } from '@ant-design/icons';
import type { SpawnEntry } from '../../api/types';
import type { SpawnRowItem } from './useSpawnsEditor';
import { calcTargetStock, mapTitle, resolveMapId } from './utils';

interface SpawnTableProps {
  rows: SpawnRowItem[];
  loading: boolean;
  disabled: boolean;
  page: number;
  pageSize: number;
  onPageChange: (page: number, pageSize: number) => void;
  mapNames: Record<string, string>;
  mapOptions: Array<{ value: string; label: string }>;
  monsterOptions: Array<{ value: string; label: string }>;
  rate: number;
  multiplier: number;
  maxCount: number;
  maxInterval: number;
  onUpdateRow: (row: number, patch: Partial<SpawnEntry>) => void;
  onToggleDelete: (row: number) => void;
  onRevertRow: (row: number) => void;
}

export const SpawnTable: React.FC<SpawnTableProps> = ({
  rows,
  loading,
  disabled,
  page,
  pageSize,
  onPageChange,
  mapNames,
  mapOptions,
  monsterOptions,
  rate,
  multiplier,
  maxCount,
  maxInterval,
  onUpdateRow,
  onToggleDelete,
  onRevertRow,
}) => {
  const columns: ColumnsType<SpawnRowItem> = useMemo(
    () => [
      {
        title: '行号',
        dataIndex: 'row',
        width: 72,
        sorter: (a, b) => a.row - b.row,
        render: (row: number, record) => (
          <Space size={4} direction="vertical">
            <Typography.Text type="secondary" className="tabular-nums" style={{ fontSize: 12 }}>
              #{row + 1}
            </Typography.Text>
            {record.isDeleted ? (
              <Tag color="error" style={{ margin: 0, fontSize: 11, lineHeight: '16px' }}>待删</Tag>
            ) : record.isEdited ? (
              <Tag color="success" style={{ margin: 0, fontSize: 11, lineHeight: '16px' }}>已改</Tag>
            ) : null}
          </Space>
        ),
      },
      {
        title: '地图',
        dataIndex: 'mapName',
        width: 170,
        sorter: (a, b) =>
          mapTitle(a.mapName, mapNames).localeCompare(mapTitle(b.mapName, mapNames), 'zh-CN', {
            numeric: true,
          }),
        render: (val: string, record) => {
          const title = mapTitle(val, mapNames);
          return (
            <div>
              <AutoComplete
                size="small"
                style={{ width: 140 }}
                popupMatchSelectWidth={false}
                disabled={disabled || record.isDeleted}
                value={val}
                options={mapOptions}
                filterOption={(input, option) => {
                  const q = input.trim().toLowerCase();
                  return (
                    (option?.value?.toLowerCase().includes(q) ?? false) ||
                    (option?.label?.toLowerCase().includes(q) ?? false)
                  );
                }}
                onChange={(next) => {
                  const resolved = resolveMapId(next, mapNames);
                  onUpdateRow(record.row, { mapName: resolved });
                }}
              />
              {title && title !== val && (
                <div>
                  <Typography.Text type="secondary" style={{ fontSize: 11 }}>
                    {title}
                  </Typography.Text>
                </div>
              )}
            </div>
          );
        },
      },
      {
        title: '怪物名称',
        dataIndex: 'name',
        width: 180,
        sorter: (a, b) => a.name.localeCompare(b.name, 'zh-CN'),
        render: (val: string, record) => (
          <AutoComplete
            size="small"
            style={{ width: 160 }}
            popupMatchSelectWidth={false}
            disabled={disabled || record.isDeleted}
            value={val}
            options={monsterOptions}
            filterOption={(input, option) =>
              option?.value?.toLowerCase().includes(input.trim().toLowerCase()) ?? false
            }
            onChange={(next) => onUpdateRow(record.row, { name: next })}
          />
        ),
      },
      {
        title: 'X 坐标',
        dataIndex: 'x',
        width: 96,
        sorter: (a, b) => a.x - b.x,
        render: (val: number, record) => (
          <InputNumber
            size="small"
            className="tabular-nums"
            style={{ width: 78 }}
            min={0}
            max={99999}
            precision={0}
            disabled={disabled || record.isDeleted}
            value={val}
            onChange={(v) => {
              if (typeof v === 'number' && Number.isInteger(v)) onUpdateRow(record.row, { x: v });
            }}
          />
        ),
      },
      {
        title: 'Y 坐标',
        dataIndex: 'y',
        width: 96,
        sorter: (a, b) => a.y - b.y,
        render: (val: number, record) => (
          <InputNumber
            size="small"
            className="tabular-nums"
            style={{ width: 78 }}
            min={0}
            max={99999}
            precision={0}
            disabled={disabled || record.isDeleted}
            value={val}
            onChange={(v) => {
              if (typeof v === 'number' && Number.isInteger(v)) onUpdateRow(record.row, { y: v });
            }}
          />
        ),
      },
      {
        title: '半径',
        dataIndex: 'range',
        width: 92,
        sorter: (a, b) => a.range - b.range,
        render: (val: number, record) => (
          <InputNumber
            size="small"
            className="tabular-nums"
            style={{ width: 74 }}
            min={0}
            max={5000}
            precision={0}
            disabled={disabled || record.isDeleted}
            value={val}
            onChange={(v) => {
              if (typeof v === 'number' && Number.isInteger(v)) {
                onUpdateRow(record.row, { range: v });
              }
            }}
          />
        ),
      },
      {
        title: '间隔（分）',
        dataIndex: 'interval',
        width: 108,
        sorter: (a, b) => a.interval - b.interval,
        render: (val: number, record) => (
          <InputNumber
            size="small"
            className="tabular-nums"
            style={{ width: 88 }}
            min={1}
            max={maxInterval}
            precision={0}
            disabled={disabled || record.isDeleted}
            value={val}
            onChange={(v) => {
              if (typeof v === 'number' && Number.isInteger(v)) {
                onUpdateRow(record.row, { interval: v });
              }
            }}
          />
        ),
      },
      {
        title: '基础数量',
        dataIndex: 'count',
        width: 108,
        sorter: (a, b) => a.count - b.count,
        render: (val: number, record) => (
          <InputNumber
            size="small"
            className="tabular-nums"
            style={{ width: 88 }}
            min={1}
            max={maxCount}
            precision={0}
            disabled={disabled || record.isDeleted}
            value={val}
            onChange={(v) => {
              if (typeof v === 'number' && Number.isInteger(v)) {
                onUpdateRow(record.row, { count: v });
              }
            }}
          />
        ),
      },
      {
        title: '目标存量',
        key: 'targetStock',
        width: 96,
        align: 'right',
        sorter: (a, b) =>
          calcTargetStock(a.count, rate, multiplier) - calcTargetStock(b.count, rate, multiplier),
        render: (_, record) => (
          <Typography.Text strong className="tabular-nums">
            {calcTargetStock(record.count, rate, multiplier).toLocaleString('zh-CN')}
          </Typography.Text>
        ),
      },
      {
        title: '操作',
        key: 'actions',
        width: 100,
        fixed: 'right',
        className: 'spawn-action-cell',
        render: (_, record) => (
          <Space size={4}>
            {record.isEdited && !record.isDeleted && (
              <Tooltip title="撤销本行修改">
                <Button
                  size="small"
                  type="text"
                  icon={<RollbackOutlined />}
                  disabled={disabled}
                  onClick={() => onRevertRow(record.row)}
                />
              </Tooltip>
            )}
            <Button
              size="small"
              type={record.isDeleted ? 'default' : 'text'}
              danger={!record.isDeleted}
              icon={record.isDeleted ? <UndoOutlined /> : <DeleteOutlined />}
              disabled={disabled}
              onClick={() => onToggleDelete(record.row)}
            >
              {record.isDeleted ? '撤销' : '删除'}
            </Button>
          </Space>
        ),
      },
    ],
    [
      disabled,
      mapNames,
      mapOptions,
      monsterOptions,
      rate,
      multiplier,
      maxCount,
      maxInterval,
      onUpdateRow,
      onToggleDelete,
      onRevertRow,
    ],
  );

  return (
    <Table<SpawnRowItem>
      rowKey="row"
      size="small"
      className="compact-table"
      loading={loading}
      columns={columns}
      dataSource={rows}
      scroll={{ x: 1120 }}
      rowClassName={(record) =>
        record.isDeleted
          ? 'spawn-row-deleted'
          : record.isEdited
            ? 'spawn-row-changed'
            : ''
      }
      pagination={{
        current: page,
        pageSize,
        showSizeChanger: true,
        pageSizeOptions: ['25', '50', '100', '200'],
        showQuickJumper: true,
        showTotal: (total, range) => `第 ${range[0]}-${range[1]} 条 / 共 ${total} 条刷新点`,
        onChange: onPageChange,
      }}
    />
  );
};
