import { Sparkles } from 'lucide-react';
import { StatusPill } from '@/shared/ui/Badge';
import { Card } from '@/shared/ui/Card';

export function AiAssistantPlaceholderPage() {
  const samplePrompts = [
    'เดือน ก.ย. 2026 เครื่อง S-TW-21 มี OEE เฉลี่ยเท่าไร และวันไหนหยุดนานที่สุด?',
    'สรุปสาเหตุหยุดเครื่อง 3 อันดับแรก พร้อมเวลาที่หายไปเทียบ ERP',
    'Lot ไหนที่ยังรอผล QC นานเกิน 3 วัน?',
  ];

  return (
    <div className="space-y-6">
      <div className="flex flex-col items-start gap-1.5">
        <StatusPill tone="brand">Beta</StatusPill>
        <h1 className="text-[28px] font-bold leading-tight">ถาม AI — ผู้ช่วยวิเคราะห์ข้อมูลโรงงาน</h1>
        <p className="text-[13px] text-muted">ฟีเจอร์นี้จะเปิดใช้งานหลังเชื่อมต่อฐานข้อมูล TimescaleDB จริงในเฟสถัดไป</p>
      </div>

      <Card className="border-brand/30">
        <div className="flex items-start gap-4">
          <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-brand/8 text-brand">
            <Sparkles className="h-5 w-5" />
          </div>
          <div className="min-w-0 flex-1 space-y-3">
            <div className="text-sm font-semibold">ตัวอย่างคำถามที่รองรับในอนาคต</div>
            <div className="space-y-2">
              {samplePrompts.map((p) => (
                <div key={p} className="rounded-[10px] border border-line bg-inset px-3.5 py-2.5 text-[13px] text-ink-2">
                  “{p}”
                </div>
              ))}
            </div>
          </div>
        </div>
      </Card>
    </div>
  );
}
