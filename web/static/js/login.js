// The login page only needs the theme menu.
import { themeMenu } from "./ui.js";
themeMenu(document.getElementById("themeBtn"), document.getElementById("themeMenu"));
document.querySelector('input[name="password"]')?.focus();
