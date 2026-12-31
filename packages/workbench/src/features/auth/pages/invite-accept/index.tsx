import {
  acceptWorkspaceInvitation,
  getInvitationPreview,
  type InvitationPreviewResponse,
} from '@solomast/api-client';
import { useNavigate } from '@tanstack/react-router';
import { useEffect, useState } from 'react';

import { useApiClient } from '../../../../core/api-context';
import { useWorkspace } from '../../../../core/workspace-context';
import { BrandMarkIcon } from '../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { SurfaceCard } from '../../../../shared/components/ui/surface-card';

const INVITE_INPUT_CLS =
  'h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] transition-colors hover:border-[var(--sm-border-hover)] focus:border-[var(--sm-focus-ring)] focus:outline-none';

function extractErrorMessage(err: unknown, fallback: string): string {
  if (err && typeof err === 'object') {
    const rec = err as { error?: { message?: string }; message?: string };
    if (rec.error?.message) return rec.error.message;
    if (rec.message) return rec.message;
  }
  return fallback;
}

export interface InviteAcceptPageProps {
  token: string;
}

/** Public onboarding view for accepting a team workspace invitation link. */
export function InviteAcceptPage({ token }: InviteAcceptPageProps) {
  const client = useApiClient();
  const navigate = useNavigate();
  const { authenticated, user, refreshSession, switchWorkspace } = useWorkspace();

  const [preview, setPreview] = useState<InvitationPreviewResponse | null>(null);
  const [loadError, setLoadError] = useState('');
  const [username, setUsername] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [password, setPassword] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [submitError, setSubmitError] = useState('');

  useEffect(() => {
    let active = true;
    void getInvitationPreview({ client, path: { token } })
      .then((data) => {
        if (!active) return;
        setPreview(data);
        if (data.targetUsername) setUsername(data.targetUsername);
      })
      .catch((error: unknown) => {
        if (!active) return;
        setLoadError(extractErrorMessage(error, '邀请链接无效或已过期'));
      });
    return () => {
      active = false;
    };
  }, [client, token]);

  const handleAccept = async () => {
    setSubmitting(true);
    setSubmitError('');
    try {
      const data = await acceptWorkspaceInvitation({
        client,
        path: { token },
        body: authenticated
          ? {}
          : {
              username: username.trim(),
              displayName: displayName.trim() || undefined,
              password,
            },
      });
      await refreshSession();
      switchWorkspace(data.workspace.id);
      void navigate({ to: '/' });
    } catch (error: unknown) {
      setSubmitError(extractErrorMessage(error, '接受邀请失败'));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="flex min-h-dvh items-center justify-center bg-[var(--sm-bg-shell)] p-4">
      <SurfaceCard className="w-full max-w-md space-y-4 p-6">
        <div className="flex items-center gap-2.5">
          <div className="flex h-8 w-8 items-center justify-center rounded-[8px] bg-[var(--sm-accent-fill)] text-[var(--sm-accent-text)]">
            <BrandMarkIcon size={16} />
          </div>
          <div>
            <h1 className="text-[15px] font-semibold text-[var(--sm-text)]">加入 SoloMast 团队</h1>
            <p className="text-[12px] text-[var(--sm-text-muted)]">自托管项目与代码协作工作台</p>
          </div>
        </div>

        {loadError ? (
          <div className="rounded-[var(--sm-radius-md)] border border-[var(--sm-danger-border)] bg-[var(--sm-bg-well)] p-3 text-[12.5px] text-[var(--sm-danger-text)]">
            {loadError}
          </div>
        ) : !preview ? (
          <div className="py-6 text-center text-[12.5px] text-[var(--sm-text-muted)]">
            正在核验邀请链接…
          </div>
        ) : (
          <div className="space-y-4">
            <div className="space-y-1.5 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] p-3 text-[12.5px]">
              <div className="flex items-center justify-between gap-2">
                <span className="font-semibold text-[var(--sm-text)]">{preview.workspaceName}</span>
                <Badge tone={preview.valid ? 'ok' : 'error'}>
                  {preview.valid ? '有效邀请' : preview.status}
                </Badge>
              </div>
              <div className="text-[12px] text-[var(--sm-text-muted)]">
                邀请人：{preview.invitedBy || '管理员'} · 空间角色：
                {preview.role === 'admin' ? '空间管理员' : '普通成员'}
                {preview.accountRole === 'temporary' ? ' · 限时临时账户' : ''}
              </div>
              {preview.note ? (
                <div className="text-[12px] text-[var(--sm-text)]">备注：{preview.note}</div>
              ) : null}
            </div>

            {!preview.valid ? (
              <p className="text-[12.5px] text-[var(--sm-text-muted)]">
                该邀请链接已失效或被使用，请联系管理员重新生成。
              </p>
            ) : authenticated && user ? (
              <div className="space-y-3">
                <p className="text-[12.5px] text-[var(--sm-text-muted)]">
                  当前已登录为 <strong className="text-[var(--sm-text)]">@{user.username}</strong>
                  ，点击下方按钮即可直接加入该团队空间。
                </p>
                {submitError ? (
                  <div className="text-[12px] text-[var(--sm-danger-text)]">{submitError}</div>
                ) : null}
                <Button
                  className="w-full"
                  disabled={submitting}
                  onClick={() => void handleAccept()}
                >
                  {submitting ? '加入中…' : '接受邀请并加入工作空间'}
                </Button>
              </div>
            ) : (
              <div className="space-y-3">
                <div className="space-y-1">
                  <span className="text-[12px] font-medium text-[var(--sm-text)]">用户名</span>
                  <input
                    className={INVITE_INPUT_CLS}
                    value={username}
                    onChange={(e) => setUsername(e.target.value)}
                    placeholder="3-64 位字母、数字、._-"
                  />
                </div>
                <div className="space-y-1">
                  <span className="text-[12px] font-medium text-[var(--sm-text)]">显示昵称</span>
                  <input
                    className={INVITE_INPUT_CLS}
                    value={displayName}
                    onChange={(e) => setDisplayName(e.target.value)}
                    placeholder="可选，如 Alice"
                  />
                </div>
                <div className="space-y-1">
                  <span className="text-[12px] font-medium text-[var(--sm-text)]">登录密码</span>
                  <input
                    className={INVITE_INPUT_CLS}
                    type="password"
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    placeholder="至少 8 位字符"
                  />
                </div>
                {submitError ? (
                  <div className="text-[12px] text-[var(--sm-danger-text)]">{submitError}</div>
                ) : null}
                <Button
                  className="w-full"
                  disabled={submitting || !username.trim() || password.length < 8}
                  onClick={() => void handleAccept()}
                >
                  {submitting ? '创建账户并加入…' : '创建本地账户并加入团队'}
                </Button>
              </div>
            )}
          </div>
        )}
      </SurfaceCard>
    </div>
  );
}
