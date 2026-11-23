export interface InboxPilot {
 id:string;project_id:string;title:string;offer:string;status:string;planned_hours_low:number;planned_hours_high:number;
 interview_count:number;interview_target:number;returning_testers:number;tester_target:number;paying_target:number;weeks_complete:number;
 expense_entries:number;effort_entries:number;recorded_expense_minor:number;recorded_minutes:number;payment_status:string;stars_eligible:boolean;
 started_at:string|null;chosen_problem:string;participants:{id:string;alias:string;week_1_active:boolean;week_2_active:boolean}[];
 records:{id:string;kind:string;participant_alias:string;created_at:string;created_by:string;amount_minor:number|null;minutes:number|null;content:{notes?:string;evidence_reference?:string;saved_messages_gap?:string}}[];
}
export function pilotCash(p:Pick<InboxPilot,'expense_entries'|'recorded_expense_minor'>):string {
 return p.expense_entries?new Intl.NumberFormat('en-GB',{style:'currency',currency:'PLN'}).format(p.recorded_expense_minor/100):'Not recorded';
}
export function pilotGate(p:Pick<InboxPilot,'stars_eligible'|'started_at'|'interview_count'|'interview_target'>):string {
 if(p.stars_eligible)return 'Repeat use demonstrated · Stars not connected';
 if(p.started_at)return 'Two-week pilot in progress';
 return p.interview_count>=p.interview_target?'Prepare three consenting testers and a healthy bot':'Five customer interviews required';
}
