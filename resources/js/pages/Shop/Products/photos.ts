export const thumbnail = (url: string) =>
    /^\/catalog-media\/\d+\/original$/.test(url) ? url.replace(/original$/, 'thumbnail') : url;
