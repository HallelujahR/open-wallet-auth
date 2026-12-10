import { Button, Result, Select, Skeleton } from "antd";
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
}: {
  clientID: string;
  loginURL: string;
}) {
  const { state } = useLocation();
  const [accounts, setAccounts] = useState<BrowserAccount[]>();
  const [selected, setSelected] = useState<string | undefined>(
    state?.sessionID,
  );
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

  const selection =
    selected ?? (accounts.length === 1 ? accounts[0].session_id : undefined);
  const account = accounts.find((item) => item.session_id === selection);
  const manual = selection === "other" || (!accounts.length && !selection);

  return (
    <>
      {accounts.length > 0 && (
        <Select
          className="password-account-select"
          aria-label="选择修改密码的账号"
          placeholder="请选择要修改密码的账号"
          value={account?.session_id ?? (manual ? "other" : undefined)}
          onChange={setSelected}
          options={[
            ...accounts.map((item) => ({
              value: item.session_id,
              label: item.email || item.phone || item.username || item.id,
            })),
            { value: "other", label: "使用其他邮箱账号" },
          ]}
        />
      )}
      {account && (!account.has_password || !account.email) ? (
        <Result
          status="info"
          title="无法修改密码"
          subTitle={passwordNotice(account)}
          extra={<Link to={loginURL}>返回登录</Link>}
        />
      ) : account || manual ? (
        <ChangePasswordForm
          key={selection}
          clientID={clientID}
          loginURL={loginURL}
          email={account?.email}
        />
      ) : (
        <Result
          status="info"
          title={selected ? "账号会话已失效" : "选择要修改密码的账号"}
          extra={<Link to={loginURL}>返回登录</Link>}
        />
      )}
    </>
  );
}
