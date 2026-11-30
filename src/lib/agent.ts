import { confirm } from '@ui-sdk/solid/alert-dialog';
import { createAgent, registerTools } from '@ui-sdk/solid/agent';

let initialized = false;
let agentInstance: ReturnType<typeof createAgent> | null = null;

export function getAgentBridge() {
  if (!agentInstance) {
    agentInstance = createAgent({
      allow: async (step) => {
        if (!step.confirm) return true;
        return confirm({
          title: '确认执行自动化操作？',
          description: step.confirm,
          confirmLabel: '允许执行',
          cancelLabel: '拒绝',
        });
      },
    });
  }
  return agentInstance;
}

export function initWatchtowerAgent(): () => void {
  if (typeof window === 'undefined' || initialized) return () => {};
  initialized = true;
  const agent = getAgentBridge();
  const unregister = registerTools(agent, { allow: () => true });
  return () => {
    unregister();
    initialized = false;
  };
}
