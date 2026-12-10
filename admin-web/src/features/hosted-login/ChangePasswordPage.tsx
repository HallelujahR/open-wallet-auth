import { Button, Result, Skeleton } from "antd";
import { useEffect, useState } from "react";
import { Link, useLocation } from "react-router-dom";
import { publicAuthApi } from "../../api/auth";
import type { BrowserAccount } from "../../types/api";
import { ChangePasswordForm } from "./ChangePasswordForm";

const methodNames: Record<string, string> = {
  wallet: "钱包",
  github: "GitHub",
  google: "Google",
  phone: "手机验证码",
};

function passwordNotice(account: BrowserAccount) {
  if (account.has_password) return "此账号尚未绑定邮箱，无法通过邮箱修改密码。";
  const methods = (account.login_methods || []).map(
    (method) => methodNames[method] || method,
  );
  if (methods.length === 1)
    return `您使用${methods[0]}登录，未设置统一账号密码，无法修改密码。`;
  if (methods.length > 1)
    return `此账号可使用${methods.join("、")}登录，未设置统一账号密码，无法修改密码。`;
  return "此账号未设置统一账号密码，无法修改密码。";
}

export function ChangePasswordPage({
  clientID,
  loginURL,
  accountID,
}: {
  clientID: string;
  loginURL: string;
  accountID: string | null;
}) {
  const { state } = useLocation();
  const [accounts, setAccounts] = useState<BrowserAccount[]>();
  const [error, setError] = useState("");
  const [retry, setRetry] = useState(0);

  useEffect(() => {
    let active = true;
    setError("");
    publicAuthApi
      .sessions(clientID, true)
      .then(({ items }) => {
        if (active) setAccounts(items);
      })
      .catch(() => {
        if (active) setError("暂时无法读取账号，请重试。");
      });
    return () => {
      active = false;
    };
  }, [clientID, retry]);

  if (error)
    return (
      <Result
        status="warning"
        title={error}
        extra={
          <Button onClick={() => setRetry((value) => value + 1)}>重试</Button>
        }
      />
    );
  if (!accounts) return <Skeleton active paragraph={{ rows: 5 }} />;

  // Old in-app links may still carry a browser session selector in history.
  const sessionID = state?.sessionID;
  const account =
    accountID !== null
      ? accounts.find((item) => item.id === accountID)
      : sessionID
        ? accounts.find((item) => item.session_id === sessionID)
        : accounts.length === 1
          ? accounts[0]
          : undefined;

  if (account) {
    if (!account.has_password || !account.email) {
      return (
        <Result
          status="info"
          title="无法修改密码"
          subTitle={passwordNotice(account)}
          extra={<Link to={loginURL}>返回登录</Link>}
        />
      );
    }
    return (
      <ChangePasswordForm
        key={account.id}
        clientID={clientID}
        loginURL={loginURL}
        account={account}
      />
    );
  }
  if (
    accountID === null &&
    (sessionID === "other" || (!sessionID && !accounts.length))
  ) {
    return <ChangePasswordForm clientID={clientID} loginURL={loginURL} />;
  }
  const expired = accountID !== null || !!sessionID;
  return (
    <Result
      status="info"
      title={expired ? "此账号的登录状态已失效" : "请从要修改密码的账号进入"}
      subTitle={
        expired
          ? "请先用该账号登录，再重新打开修改密码页面。"
          : "当前浏览器登录了多个账号。请返回账号列表，点击对应账号的「修改密码」。"
      }
      extra={<Link to={loginURL}>返回登录</Link>}
    />
  );
}
