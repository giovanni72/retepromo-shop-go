export type PrintAssignment = { code_id: number; minimum: number | null; excluded: number[] };
export type PrintCatalog = {
    assignment: PrintAssignment;
    codes: { id: number; code: string; name: string; active: boolean }[];
    choices: {
        id: number;
        code_id: number;
        position_id: number;
        position: string;
        technique: string;
        missing_prices: boolean;
    }[];
};
