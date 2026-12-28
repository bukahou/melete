/** 登录这一族页面的地址；登录之后回到哪一直跟着走。 */
const withReturn = (path: string) => (returnTo: string) => (returnTo === "/" ? path : `${path}?return=${encodeURIComponent(returnTo)}`);

export const authPages = {
  chooser: withReturn("/auth/login"),
  password: withReturn("/auth/login/password"),
  register: withReturn("/auth/register"),
  recovery: withReturn("/auth/recovery"),
};

/** 「我的」，打开就展开改密码。 */
export const CHANGE_PASSWORD_HREF = "/me?change=password";
