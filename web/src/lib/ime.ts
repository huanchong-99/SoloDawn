// keyCode 229: Safari sends compositionend before the keydown that ends it (WebKit bug 165004).
export const imeKey = (event: KeyboardEvent) => event.isComposing || event.keyCode === 229;
