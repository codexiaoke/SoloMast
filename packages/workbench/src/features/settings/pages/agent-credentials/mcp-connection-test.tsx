import type { ExternalAgent } from '@solomast/api-client';
import { useState } from 'react';
import { Button } from '../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';

interface Props {
  endpoint: string;
  projects: readonly { id: string; name: string }[];
  projectId?: string;
  issued: { agent: ExternalAgent; token: string } | null;
}

export function McpConnectionTest({ endpoint, projects, projectId: source, issued }: Props) {
  const targets =
    issued && !issued.agent.allProjects
      ? projects.filter((p) => issued.agent.grants.some((g) => g.projectId === p.id))
      : projects;
  const [target, setTarget] = useState(
    source && targets.some((p) => p.id === source) ? source : issued ? (targets[0]?.id ?? '') : '',
  );
  const projectId = targets.some((p) => p.id === target) ? target : '';
  const [input, setInput] = useState('');
  const [testing, setTesting] = useState(false);
  const [result, setResult] = useState('');
  const token = issued?.token ?? input.trim();
  async function test() {
    setTesting(true);
    setResult('');
    try {
      const res = await fetch(endpoint, {
        method: 'POST',
        redirect: 'error',
        credentials: 'omit',
        signal: AbortSignal.timeout(12000),
        headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
        body: JSON.stringify({
          jsonrpc: '2.0',
          id: 1,
          method: projectId ? 'tools/call' : 'tools/list',
          params: projectId
            ? { name: 'solomast_get_project_context', arguments: { projectId } }
            : undefined,
        }),
      });
      if (!res.ok) {
        setResult('连接失败，请检查令牌和接入地址。');
        return;
      }
      const body = await res.json();
      const data = body.result;
      if (!projectId) {
        setResult(Array.isArray(data?.tools) ? 'MCP 连接成功。' : '无法获取 MCP 工具列表。');
        return;
      }
      const ok =
        data && !data.isError && JSON.parse(data.content[0].text).project?.id === projectId;
      setResult(ok ? '连接成功，可以读取所选项目。' : '读取失败，请检查所选项目的授权。');
    } catch {
      setResult('无法连接 MCP 服务，请检查网络和接入地址。');
    } finally {
      setTesting(false);
    }
  }
  return (
    <div className="flex flex-wrap items-center gap-2">
      {!issued && (
        <input
          aria-label="测试用令牌"
          placeholder="粘贴已有令牌"
          type="password"
          autoComplete="off"
          value={input}
          disabled={testing}
          onChange={(e) => {
            setInput(e.target.value);
            setResult('');
          }}
          className="min-w-0 rounded-md border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2 py-1.5"
        />
      )}
      <fieldset disabled={testing} className="min-w-0 w-full sm:w-60">
        <PopoverSelect
          ariaLabel="连接测试范围"
          fullWidth
          value={projectId}
          options={[
            { id: '', label: '仅测试 MCP 连接' },
            ...targets.map((p) => ({ id: p.id, label: p.name })),
          ]}
          onChange={(id) => {
            setTarget(id);
            setResult('');
          }}
        />
      </fieldset>
      <Button
        size="sm"
        variant="secondary"
        onClick={() => void test()}
        disabled={!token || testing}
      >
        {testing ? '连接中…' : projectId ? '测试项目连接' : '测试连接'}
      </Button>
      <span role="status" className="text-xs">
        {result}
      </span>
    </div>
  );
}
