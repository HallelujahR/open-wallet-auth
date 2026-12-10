import { useRef, useState } from "react";
import { Link } from "react-router-dom";
import { ArrowLeftOutlined, LockOutlined } from "@ant-design/icons";
import { Alert, Button, Form, Input, Result, Typography } from "antd";
import { publicAuthApi } from "../../api/auth";
import { ApiError } from "../../api/client";
import type { BrowserAccount } from "../../types/api";
import { EmailField } from "./EmailField";

type PasswordChangeValues = {
  email: string;
  current_password: string;
  new_password: string;
  confirm_password: string;
};

export function ChangePasswordForm({
  clientID,
  loginURL,
  account,
}: {
  clientID: string;
  loginURL: string;
  account?: BrowserAccount;
}) {
  const [error, setError] = useState("");
  const [changedEmail, setChangedEmail] = useState("");
  const [loading, setLoading] = useState(false);
  const busy = useRef(false);

  async function submit({
    email,
    current_password,
    new_password,
  }: PasswordChangeValues) {
    if (busy.current) return;
    busy.current = true;
    setLoading(true);
    setError("");
    try {
      const result = await publicAuthApi.login({
        client_id: clientID,
        email: email.trim(),
        password: current_password,
      });
      if (account && result.user.id !== account.id) {
        setError("账号信息已变化，请从原账号重新进入。");
        return;
      }
      await publicAuthApi.changePassword(clientID, result.token.access_token, {
        current_password,
        new_password,
      });
      setChangedEmail(email.trim());
    } catch (err) {
      if (err instanceof ApiError && err.code === "AUTH_INVALID_CREDENTIALS") {
        setError("邮箱或旧密码不正确，请重新输入。");
      } else if (err instanceof ApiError && err.code === "AUTH_RATE_LIMITED") {
        setError("尝试次数过多，请稍后再试。");
      } else {
        setError(err instanceof Error ? err.message : "修改失败，请稍后重试。");
      }
    } finally {
      busy.current = false;
      setLoading(false);
    }
  }

  if (changedEmail) {
    return (
      <Result
        status="success"
        title="密码已修改"
        subTitle={`${changedEmail} 下次使用密码登录接入平台时，请使用新密码。`}
        extra={<Link to={loginURL}>返回统一登录</Link>}
      />
    );
  }
  return (
    <>
      <Link to={loginURL} className="auth-back ant-btn ant-btn-text">
        <ArrowLeftOutlined /> 返回登录
      </Link>
      <div className="auth-card-heading">
        <Typography.Title level={2}>修改密码</Typography.Title>
        <Typography.Paragraph type="secondary">
          此页用于修改统一账号的邮箱登录密码。仅使用钱包、GitHub 或 Google
          登录的用户，请返回登录页，选择原登录方式。
        </Typography.Paragraph>
      </div>
      {error && (
        <Alert className="page-alert" type="error" showIcon message={error} />
      )}
      <Form<PasswordChangeValues>
        layout="vertical"
        size="large"
        requiredMark={false}
        initialValues={{ email: account?.email }}
        onFinish={submit}
        disabled={loading}
      >
        <EmailField readOnly={!!account} />
        <Form.Item
          label="旧密码"
          name="current_password"
          rules={[{ required: true, message: "请输入旧密码" }]}
        >
          <Input.Password
            prefix={<LockOutlined />}
            autoComplete="current-password"
          />
        </Form.Item>
        <Form.Item
          label="新密码"
          name="new_password"
          dependencies={["current_password"]}
          rules={[
            { required: true, min: 8, message: "新密码至少 8 位" },
            ({ getFieldValue }) => ({
              async validator(_, value) {
                if (value && value === getFieldValue("current_password"))
                  throw new Error("新密码不能与旧密码相同");
                if (value && new TextEncoder().encode(value).length > 72)
                  throw new Error("新密码不能超过 72 字节");
              },
            }),
          ]}
        >
          <Input.Password
            prefix={<LockOutlined />}
            autoComplete="new-password"
            placeholder="至少 8 位密码"
          />
        </Form.Item>
        <Form.Item
          label="确认新密码"
          name="confirm_password"
          dependencies={["new_password"]}
          rules={[
            { required: true, message: "请再次输入新密码" },
            ({ getFieldValue }) => ({
              async validator(_, value) {
                if (value && value !== getFieldValue("new_password"))
                  throw new Error("两次输入的新密码不一致");
              },
            }),
          ]}
        >
          <Input.Password
            prefix={<LockOutlined />}
            autoComplete="new-password"
            placeholder="再次输入新密码"
          />
        </Form.Item>
        <Button block type="primary" htmlType="submit" loading={loading}>
          保存新密码
        </Button>
      </Form>
    </>
  );
}
