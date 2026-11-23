import {describe,it,expect} from 'vitest';
import {pilotCash,pilotGate} from '../src/lib/inbox-pilots';
describe('Inbox experiment truth labels',()=>{
 it('distinguishes unrecorded expenses from recorded zero and converts grosz',()=>{expect(pilotCash({expense_entries:0,recorded_expense_minor:0})).toBe('Not recorded');expect(pilotCash({expense_entries:1,recorded_expense_minor:1234})).toContain('12.34');expect(pilotCash({expense_entries:1,recorded_expense_minor:0})).not.toBe('Not recorded');});
 it('never treats retention as connected payments',()=>{expect(pilotGate({stars_eligible:true,started_at:'2026-01-01',interview_count:5,interview_target:5})).toContain('Stars not connected');expect(pilotGate({stars_eligible:false,started_at:null,interview_count:0,interview_target:5})).toContain('interviews required');});
});
