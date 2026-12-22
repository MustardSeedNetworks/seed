import { useTranslation } from 'react-i18next';
import type { Rule, Status } from '../../types/generated/wifi-anomalies-response';

interface WiFiRulesNotRunProps {
  status: Pick<Status, 'needsCapture' | 'needsWiredData'>;
}

/**
 * WiFiRulesNotRun names the detection rules that could not run, by what they
 * lack: a monitor-mode capture source (seed#2351) or wired discovery data
 * (seed#3389). Without it an empty result reads as a clean one. The daemon
 * omits each list once its rules can run.
 */
export function WiFiRulesNotRun({ status }: WiFiRulesNotRunProps) {
  const { t } = useTranslation('pages');
  return (
    <>
      <RuleList
        reason={t('wifi.needsCapture')}
        rules={status.needsCapture}
        testId="wifi-needs-capture"
      />
      <RuleList
        reason={t('wifi.needsWiredData')}
        rules={status.needsWiredData}
        testId="wifi-needs-wired-data"
      />
    </>
  );
}

interface RuleListProps {
  reason: string;
  rules: Rule[] | undefined;
  testId: string;
}

function RuleList({ reason, rules, testId }: RuleListProps) {
  if (!rules?.length) {
    return null;
  }
  return (
    <div data-testid={testId} className="stack-2xs">
      <p className="text-xs text-text-muted">{reason}</p>
      <ul className="text-xs text-text-secondary">
        {rules.map((r) => (
          <li key={r.id} data-testid={`${testId}-rule`}>
            {r.title}
          </li>
        ))}
      </ul>
    </div>
  );
}
