export type OrderForms = {
    operation: string;
    event_key: string;
    note_key: string;
    failed: string;
    input: Record<string, string>;
    errors: Record<string, string>;
    stale: boolean;
} | null;
export function useOrderForms(props: { orderForms: OrderForms; order: { id: number } }) {
    function oldInput(scope: string, field: string) {
        return props.orderForms?.failed === scope ? props.orderForms.input[field] : undefined;
    }
    function errors(scope: string, local: Record<string, string | undefined>) {
        return { ...(props.orderForms?.failed === scope ? props.orderForms.errors : {}), ...local };
    }
    function blocked(scope: string) {
        return props.orderForms?.failed === scope && props.orderForms.stale;
    }
    function scopeFor(formName: string) {
        return formName + ':' + props.order.id;
    }
    return { oldInput, errors, blocked, scopeFor };
}
