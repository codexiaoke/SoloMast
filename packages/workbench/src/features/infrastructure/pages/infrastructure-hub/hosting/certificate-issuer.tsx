import { useState } from 'react';
import { ChevronIcon } from '../../../../../shared/components/icons/glyphs';
import { muted } from '../apps/store';
import { AccountFields } from './certificate-accounts';
import { algorithms, managedLabel } from './certificate-model';
import { grid, Input, line, Pick } from './fields';
import { type Item, resourceOptions, type Spec, toOptions } from './hosting';

export const managedChoice = 'managed';

interface Props {
  ca: boolean;
  accounts: Item[];
  primary: string;
  name: string;
  setName: (name: string) => void;
  algorithm: string;
  setAlgo: (id: string) => void;
  account: string;
  choose: (id: string) => void;
  newAccount: Spec;
  setAccount: (v: Spec) => void;
}

export function IssuerOptions({
  ca,
  accounts,
  primary,
  name,
  setName,
  algorithm,
  setAlgo,
  account,
  choose,
  newAccount,
  setAccount,
}: Props) {
  const [expanded, show] = useState(false);
  const managed = account === managedChoice;
  const current = accounts.find((r) => r.id === account);
  return (
    <div className={`${line} space-y-4`}>
      {!ca && (
        <div className="flex items-center justify-between gap-3">
          <button
            type="button"
            className="flex shrink-0 items-center gap-1 font-medium"
            aria-expanded={expanded}
            onClick={() => show(!expanded)}
          >
            <ChevronIcon size={14} direction={expanded ? 'down' : 'right'} />
            高级选项
          </button>
          <span className={`${muted} truncate`}>
            {managed ? managedLabel : current?.spec.name || '新建 ACME 账户'}
          </span>
        </div>
      )}
      {(ca || expanded) && (
        <>
          <div className={grid}>
            <Input
              label="证书名称"
              value={name}
              set={setName}
              placeholder={primary || '默认使用主域名'}
            />
            <Pick
              label="证书密钥算法"
              value={algorithm}
              set={setAlgo}
              options={toOptions(algorithms)}
            />
            {ca && !accounts.length ? (
              <h3 className="font-semibold sm:col-span-2">新建本地 CA</h3>
            ) : (
              <Pick
                wide
                label={ca ? '签发机构' : 'ACME 账户'}
                value={account}
                set={choose}
                options={[
                  ...(!ca
                    ? [
                        {
                          id: managedChoice,
                          label: managedLabel,
                          description: '默认 · 当前工作空间专用',
                        },
                      ]
                    : []),
                  ...resourceOptions(accounts),
                  { id: '', label: ca ? '新建本地 CA' : '新建 ACME 账户' },
                ]}
                hint={managed ? '首次申请时由面板自动注册，后续申请和续签共用此账户。' : undefined}
              />
            )}
          </div>
          {!account && <AccountFields v={newAccount} set={setAccount} />}
        </>
      )}
    </div>
  );
}
